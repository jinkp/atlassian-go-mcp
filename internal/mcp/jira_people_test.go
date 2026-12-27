package mcpserver_test

import "testing"

func TestJiraCurrentUser(t *testing.T) {
	f := newFakeAPI(t, map[string]string{"GET /rest/api/3/myself": `{"accountId":"a1","displayName":"Ana","emailAddress":"ana@x.test","timeZone":"America/Lima","active":true}`})
	f.has(f.call("get_current_user", nil), `"account_id":"a1"`, `"display_name":"Ana"`, `"email":"ana@x.test"`, `"time_zone":"America/Lima"`, `"active":true`)
}
