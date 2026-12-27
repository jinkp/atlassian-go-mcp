package bitbucket_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestRequestChanges(t *testing.T) {
	status := http.StatusOK
	svc := newSvc(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/repositories/acme/repo/pullrequests/7/request-changes" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(status)
		fmt.Fprint(w, `{"type":"error","error":{"message":"already merged"}}`)
	})
	if err := svc.RequestChanges(context.Background(), "acme", "repo", 7); err != nil {
		t.Error(err)
	}
	status = http.StatusBadRequest
	if err := svc.RequestChanges(context.Background(), "acme", "repo", 7); err == nil || !strings.Contains(err.Error(), "already merged") {
		t.Errorf("%v", err)
	}
}
