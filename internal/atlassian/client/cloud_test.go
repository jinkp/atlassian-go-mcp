package client

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const cloudID = "11223344-a1b2-3c4d-5e6f-aabbccddeeff"

func TestCloudAddresses(t *testing.T) {
	cfg := Config{BaseURL: "https://acme.atlassian.net", Email: "a", APIToken: "tok"}
	c, err := NewCloud(cfg)
	if err != nil || c.JiraURL != cfg.BaseURL || c.ConfluenceURL != cfg.BaseURL || c.SiteURL != cfg.BaseURL || c.API != c.Site {
		t.Errorf("without a cloud ID nothing changes: %+v, %v", c, err)
	}
	cfg.CloudID = " " + cloudID + " "
	c, err = NewCloud(cfg)
	if err != nil || c.JiraURL != "https://api.atlassian.com/ex/jira/"+cloudID || c.ConfluenceURL != "https://api.atlassian.com/ex/confluence/"+cloudID || c.SiteURL != cfg.BaseURL {
		t.Errorf("%+v, %v", c, err)
	}
	for _, bad := range []string{"acme", "https://acme.atlassian.net", cloudID + "/../x", cloudID + "  # mine", strings.Repeat("a", 36)} {
		cfg.CloudID = bad
		if _, err := NewCloud(cfg); err == nil || !strings.Contains(err.Error(), "ATLASSIAN_CLOUD_ID") || !strings.Contains(err.Error(), "_edge/tenant_info") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

// Each client sends the token only to its own address.
func TestCloudCredentials(t *testing.T) {
	seen := map[string]bool{}
	server := func(name string) string {
		s := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			_, _, ok := r.BasicAuth()
			seen[name+r.URL.Path] = ok
		}))
		t.Cleanup(s.Close)
		return s.URL
	}
	site, gateway := server("site"), server("gateway")
	old := gatewayURL
	gatewayURL = gateway
	defer func() { gatewayURL = old }()
	c, err := NewCloud(Config{BaseURL: site, Email: "a", APIToken: "tok", CloudID: cloudID})
	if err != nil {
		t.Fatal(err)
	}
	get := func(cl *Client, url string) {
		req, _ := http.NewRequest(http.MethodGet, url, nil)
		resp, err := cl.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	get(c.API, c.JiraURL+"/a")
	get(c.API, c.ConfluenceURL+"/b")
	get(c.API, c.SiteURL+"/c")
	get(c.Site, c.SiteURL+"/d")
	get(c.Site, c.JiraURL+"/e")
	want := map[string]bool{"gateway/ex/jira/" + cloudID + "/a": true, "gateway/ex/confluence/" + cloudID + "/b": true, "site/c": false, "site/d": true, "gateway/ex/jira/" + cloudID + "/e": false}
	for k, w := range want {
		if got, ok := seen[k]; !ok || got != w {
			t.Errorf("%s: token %v (seen %v), want %v", k, got, ok, w)
		}
	}
}
