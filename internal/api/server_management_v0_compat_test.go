package api

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoeForge/moego/json"
)

func TestLegacyManagementCompatRoutesForT3Code(t *testing.T) {
	t.Setenv("MANAGEMENT_PASSWORD", "local-test")
	s := newTestServerWithOptions(t)

	for _, tc := range []struct {
		name, method, path, key, body string
		status                        int
	}{
		{"auth-files", "GET", "/v0/management/auth-files", "local-test", "", 200},
		{"auth-files wrong key", "GET", "/v0/management/auth-files", "wrong", "", 401},
		// An empty body reaches the handler, which rejects it as a bad request.
		{"api-call", "POST", "/v0/management/api-call", "local-test", "{}", 400},
		{"api-call wrong key", "POST", "/v0/management/api-call", "wrong", "{}", 401},
		{"auth-files models", "GET", "/v0/management/auth-files/models?name=claude.json", "local-test", "", 200},
		{"auth-files models wrong key", "GET", "/v0/management/auth-files/models?name=claude.json", "wrong", "", 401},
		{"reset-quota", "POST", "/v0/management/reset-quota", "local-test", "{}", 400},
		{"reset-quota wrong key", "POST", "/v0/management/reset-quota", "wrong", "{}", 401},
		{"other retired route", "GET", "/v0/management/config", "local-test", "", 404},
		{"retired auth-files write", "DELETE", "/v0/management/auth-files", "local-test", "", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.RemoteAddr = "127.0.0.1:9000"
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+tc.key)
			resp := httptest.NewRecorder()
			s.engine.ServeHTTP(resp, req)
			if resp.Code != tc.status {
				t.Fatalf("status = %d, want %d, body=%s", resp.Code, tc.status, resp.Body)
			}
		})
	}

	// T3 Code reads the accounts from "files".
	req := httptest.NewRequest("GET", "/v0/management/auth-files", nil)
	req.RemoteAddr = "127.0.0.1:9000"
	req.Header.Set("Authorization", "Bearer local-test")
	resp := httptest.NewRecorder()
	s.engine.ServeHTTP(resp, req)
	var listing struct {
		Files *[]map[string]any `json:"files"`
	}
	if errUnmarshal := json.Unmarshal(resp.Body.Bytes(), &listing); errUnmarshal != nil || listing.Files == nil {
		t.Fatalf("auth-files body = %s, want a files list (error %v)", resp.Body, errUnmarshal)
	}
}
