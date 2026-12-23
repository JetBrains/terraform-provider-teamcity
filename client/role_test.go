package client

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetRoleNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/app/rest/roles/id:TEST" || r.URL.Query().Get("fields") != "id,name,included(role(id)),permissions(permission(id))" {
			t.Errorf("unexpected role URL: %s", r.URL)
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	c := NewClient(server.URL, "", "", "", 0)
	if role, err := c.GetRole("TEST"); role != nil || err != nil {
		t.Fatalf("expected missing role, got %+v, %v", role, err)
	}
}
