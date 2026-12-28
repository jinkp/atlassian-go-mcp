package client

import (
	"errors"
	"regexp"
	"strings"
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
	c.API, err = site.ForBaseURL(gatewayURL)
	return c, err
}
