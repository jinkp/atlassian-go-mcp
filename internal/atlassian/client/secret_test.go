package client

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// Whatever way the server writes the credential back, an error does not have it.
func TestErrorsDoNotRepeatTheCredential(t *testing.T) {
	const email, token = "ana@acme.example", "ATATT3x+fake/token>value=9F"
	basic := base64.StdEncoding.EncodeToString([]byte(email + ":" + token))
	inJSON, _ := json.Marshal(token)
	unicode := ""
	for _, r := range basic {
		unicode += fmt.Sprintf(`\u%04X`, r)
	}
	ways := map[string]string{
		"token": token, "pair": email + ":" + token, "basic": "Basic " + basic, "without padding": strings.TrimRight(basic, "="),
		"JSON": string(inJSON), "slashes": strings.ReplaceAll(token, "/", `\/`), "unicode": unicode, "query": url.QueryEscape(token), "path": url.PathEscape(basic),
	}
	var status int
	var text string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, "before ["+text+"] after")
	}))
	defer s.Close()
	c, err := NewClient(Config{BaseURL: s.URL, Email: email, APIToken: token})
	if err != nil {
		t.Fatal(err)
	}
	get := func() string {
		req, _ := http.NewRequest(http.MethodGet, s.URL, nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != status {
			t.Errorf("status %d, %v", resp.StatusCode, err)
		}
		return string(b)
	}
	for name, way := range ways {
		for _, status = range []int{400, 401, 403, 409, 500, 503} {
			text = way
			got := get()
			if !strings.HasPrefix(got, "before [") || !strings.HasSuffix(got, "] after") || !strings.Contains(got, "***") || strings.Contains(got, way) {
				t.Errorf("%s in a %d: %s", name, status, got)
			}
		}
	}
	status, text = 200, token
	if got := get(); got != "before ["+token+"] after" {
		t.Errorf("an answer that is not an error changed: %s", got)
	}
	status, text = 400, "the token is not valid"
	if got := get(); got != "before ["+text+"] after" {
		t.Errorf("another text changed: %s", got)
	}
}
