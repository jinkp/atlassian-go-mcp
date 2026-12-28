package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

// gatewayURL is the address where an API token with scopes works. A variable only
// for tests that build a binary for a fake server: whoever chose it would get the
// token, so it is never read from the environment or a file.
var gatewayURL = "https://api.atlassian.com"

var cloudIDRE = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

// Cloud is a site of Atlassian: where each product answers, and the client that
// has the credentials for that address.
type Cloud struct {
	API           *Client // for JiraURL and ConfluenceURL
	JiraURL       string
	ConfluenceURL string

	Site    *Client // for SiteURL
	SiteURL string
}

// NewCloud builds the clients of the site cfg.BaseURL. With a cloud ID, Jira and
// Confluence go to https://api.atlassian.com/ex/<product>/<cloud ID>, the only
// address that takes a token with scopes. Without it, everything goes to the site.
func NewCloud(cfg Config) (*Cloud, error) {
	id := strings.TrimSpace(cfg.CloudID)
	site, err := NewClient(cfg)
	if err != nil {
		return nil, err
	}
	c := &Cloud{API: site, JiraURL: cfg.BaseURL, ConfluenceURL: cfg.BaseURL, Site: site, SiteURL: cfg.BaseURL}
	if id == "" {
		return c, nil
	}
	if !cloudIDRE.MatchString(id) {
		return nil, errors.New("ATLASSIAN_CLOUD_ID is not a cloud ID (such as 11223344-a1b2-3c4d-5e6f-aabbccddeeff): open https://<your site>/_edge/tenant_info and copy cloudId")
	}
	c.JiraURL = gatewayURL + "/ex/jira/" + id
	c.ConfluenceURL = gatewayURL + "/ex/confluence/" + id
	if c.API, err = site.ForBaseURL(gatewayURL); err != nil {
		return nil, err
	}
	c.API.before = (&siteCheck{site: strings.TrimRight(cfg.BaseURL, "/"), id: id, timeout: site.timeout, retries: site.maxRetries}).run
	return c, nil
}

// ErrCloudID is returned when the site does not confirm the cloud ID as its own.
// No request was sent to the API.
var ErrCloudID = errors.New("nothing was sent to Jira or Confluence")

// CloudIDHint is what to try when Jira or Confluence do not accept the token, to
// end a message with; "" when ATLASSIAN_CLOUD_ID is already set.
func CloudIDHint(cloudID string) string {
	if strings.TrimSpace(cloudID) != "" {
		return ""
	}
	return "; a token with scopes also needs ATLASSIAN_CLOUD_ID"
}

// UnauthorizedError is the text of an error for a token that was not accepted.
// It ends with CloudIDHint. It is comparable, so errors.Is finds it.
type UnauthorizedError string

func (e UnauthorizedError) Error() string {
	return string(e) + CloudIDHint(os.Getenv("ATLASSIAN_CLOUD_ID"))
}

// siteCheck asks the site for its cloud ID, without credentials, until it
// confirms it. Requests made at the same time ask each on their own: none waits
// for another one, and each stops with its own context. The ID
// of another site, such as one left in the environment when the base URL changed,
// would read and write in a site that nobody meant.
type siteCheck struct {
	site, id string
	timeout  time.Duration
	retries  int
	ok       atomic.Bool
}

func (s *siteCheck) run(ctx context.Context) error {
	if s.ok.Load() {
		return nil
	}
	u := s.site + "/_edge/tenant_info"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return fmt.Errorf("ATLASSIAN_CLOUD_ID cannot be checked: ATLASSIAN_BASE_URL is not valid: %w", ErrCloudID)
	}
	req.Header.Set("User-Agent", userAgent)
	hc := &http.Client{Timeout: s.timeout, Transport: &RetryTransport{MaxRetries: s.retries}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("ATLASSIAN_CLOUD_ID cannot be checked: %w: %w", ErrCloudID, err)
	}
	defer resp.Body.Close()
	var info struct {
		CloudID string `json:"cloudId"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&info) != nil || info.CloudID == "" {
		return fmt.Errorf("ATLASSIAN_CLOUD_ID cannot be checked, %s answered HTTP %d without a cloudId: %w", u, resp.StatusCode, ErrCloudID)
	}
	if !strings.EqualFold(info.CloudID, s.id) {
		return fmt.Errorf("ATLASSIAN_CLOUD_ID is not the ID of %s: set it to the cloudId that %s shows, or remove it: %w", s.site, u, ErrCloudID)
	}
	s.ok.Store(true)
	return nil
}
