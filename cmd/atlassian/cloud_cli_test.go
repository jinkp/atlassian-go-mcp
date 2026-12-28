package main_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A token with scopes works only at the address of the API with the cloud ID:
// Jira and Confluence go there, and nothing goes to the site.
func TestCloudID(t *testing.T) {
	const id = "11223344-a1b2-3c4d-5e6f-aabbccddeeff"
	var api, site []string
	status, siteID := http.StatusOK, id
	server := func(seen *[]string) string {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/_edge/tenant_info" {
				_, _ = io.WriteString(w, `{"cloudId":"`+siteID+`"}`)
				return
			}
			*seen = append(*seen, r.URL.Path)
			if u, p, _ := r.BasicAuth(); u != "ana" || p != fakeToken {
				t.Errorf("credentials not sent to %s", r.URL)
			}
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"key":"A-1","fields":{},"results":[],"values":[]}`)
		}))
		t.Cleanup(s.Close)
		return s.URL
	}
	bin := buildCLI(t, "-X github.com/jinkp/atlassian-go-mcp/internal/atlassian/client.gatewayURL="+server(&api))
	env := []string{"ATLASSIAN_BASE_URL=" + server(&site), "ATLASSIAN_EMAIL=ana", "ATLASSIAN_TOKEN=" + fakeToken}
	commands := map[string]string{"jira get A-1": "/rest/api/3/issue/A-1", "confluence spaces": "/wiki/api/v2/spaces", "agile boards --project A": "/rest/agile/1.0/board", "projects get A": "/rest/api/3/project/A"}

	c := &cli{t: t, bin: bin, home: t.TempDir(), env: append(env, "ATLASSIAN_CLOUD_ID="+id)}
	for command, path := range commands {
		api, site = nil, nil
		product := "/ex/jira/"
		if strings.HasPrefix(command, "confluence") {
			product = "/ex/confluence/"
		}
		if _, errOut, code := c.run(strings.Fields(command)...); code != 0 || len(site) != 0 || len(api) != 1 || api[0] != product+id+path {
			t.Errorf("%s: exit %d, api %v, site %v, %s", command, code, api, site, errOut)
		}
	}
	status = http.StatusUnauthorized
	for command := range commands {
		if _, errOut, code := c.run(strings.Fields(command)...); code == 0 || !strings.Contains(errOut, "unauthorized") || strings.Contains(errOut, "ATLASSIAN_CLOUD_ID") {
			t.Errorf("%s: the 401 asks for what is set: exit %d, %s", command, code, errOut)
		}
	}
	status = http.StatusOK
	siteID, api = "99999999-a1b2-3c4d-5e6f-aabbccddeeff", nil
	for command := range commands {
		if _, errOut, code := c.run(strings.Fields(command)...); code == 0 || len(api) != 0 || !strings.Contains(errOut, "ATLASSIAN_CLOUD_ID is not the ID of") {
			t.Errorf("%s with the ID of another site: exit %d, api %v, %s", command, code, api, errOut)
		}
	}
	c.env = env
	for command, path := range commands {
		api, site = nil, nil
		if _, errOut, code := c.run(strings.Fields(command)...); code != 0 || len(api) != 0 || len(site) != 1 || site[0] != path {
			t.Errorf("%s without a cloud ID: exit %d, api %v, site %v, %s", command, code, api, site, errOut)
		}
	}
	status = http.StatusUnauthorized
	for command := range commands {
		if _, errOut, code := c.run(strings.Fields(command)...); code == 0 || !strings.Contains(errOut, "ATLASSIAN_CLOUD_ID") {
			t.Errorf("%s: the 401 does not name it: exit %d, %s", command, code, errOut)
		}
	}
	c.env = append(env, "ATLASSIAN_CLOUD_ID=acme")
	if _, errOut, code := c.run("jira", "get", "A-1"); code != 1 || !strings.Contains(errOut, "ATLASSIAN_CLOUD_ID") {
		t.Errorf("an ID that is not one: exit %d, %s", code, errOut)
	}
}
