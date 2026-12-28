package client

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

// maxErrorBody is what is read of an answer that is an error.
const maxErrorBody = 1 << 20

// minSecret is the shortest text that is hidden: a shorter one is no real token,
// and it would be found inside other words.
const minSecret = 8

// secretPattern finds the credential of cfg in the text of an error: the token
// or the pair of Basic, each character as it is or as JSON or a URL write it.
// nil finds nothing.
func secretPattern(cfg Config) *regexp.Regexp {
	if len(cfg.APIToken) < minSecret {
		return nil
	}
	basic := base64.StdEncoding.EncodeToString([]byte(cfg.Email + ":" + cfg.APIToken))
	var any []string
	for _, secret := range []string{strings.TrimRight(basic, "="), cfg.APIToken} {
		var b strings.Builder
		for _, c := range []byte(secret) {
			fmt.Fprintf(&b, `(?:\\?%s|\\u00(?i:%02x)|%%(?i:%02x))`, regexp.QuoteMeta(string(rune(c))), c, c)
		}
		any = append(any, b.String())
	}
	return regexp.MustCompile(`(?:` + any[0] + `(?:=|\\u003[dD]|%3[dD])*|` + any[1] + `)`)
}

// hideSecret replaces the credential with *** in an answer that is an error: a
// server may repeat what it received, and its text goes to people and to logs.
func (c *Client) hideSecret(resp *http.Response) {
	if resp.StatusCode < http.StatusBadRequest || c.secret == nil || resp.Body == nil {
		return
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody)) // what was read is enough to say what happened
	b = c.secret.ReplaceAll(b, []byte("***"))
	resp.Body = struct {
		io.Reader
		io.Closer
	}{bytes.NewReader(b), resp.Body}
	resp.ContentLength = int64(len(b))
}
