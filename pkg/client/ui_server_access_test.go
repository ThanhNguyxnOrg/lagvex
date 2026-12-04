package client

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDashboardListenAddress(t *testing.T) {
	tests := []struct {
		name   string
		addr   string
		access DashboardAccess
		want   string
	}{
		{name: "IPv4 loopback", addr: "127.4.3.2:18888", want: "127.4.3.2:18888"},
		{name: "IPv6 loopback", addr: "[::1]:18888", want: "[::1]:18888"},
		{name: "localhost is pinned", addr: "localhost:18888", want: "127.0.0.1:18888"},
		{name: "missing port", addr: "127.0.0.1"},
		{name: "empty host", addr: ":18888"},
		{name: "IPv4 wildcard", addr: "0.0.0.0:18888"},
		{name: "IPv6 wildcard", addr: "[::]:18888"},
		{name: "non-loopback IP", addr: "192.0.2.1:18888"},
		{name: "non-loopback hostname", addr: "dashboard.example:18888"},
		{name: "remote with token only", addr: "0.0.0.0:18888", access: DashboardAccess{Token: "test-token"}},
		{name: "remote without token", addr: "0.0.0.0:18888", access: DashboardAccess{AllowRemote: true}},
		{name: "remote with blank token", addr: "0.0.0.0:18888", access: DashboardAccess{AllowRemote: true, Token: " "}},
		{name: "remote with opt-in and token", addr: ":18888", access: DashboardAccess{AllowRemote: true, Token: "test-token"}, want: ":18888"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server, err := (&UIServer{}).newHTTPServer(tt.addr, tt.access)
			if tt.want == "" {
				if err == nil {
					t.Fatalf("expected %q to be rejected", tt.addr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if server.Addr != tt.want {
				t.Fatalf("address = %q, want %q", server.Addr, tt.want)
			}
		})
	}
}

func TestDashboardBearerAuthentication(t *testing.T) {
	const token = "test-token"
	server, err := (&UIServer{}).newHTTPServer(":18888", DashboardAccess{AllowRemote: true, Token: token})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name          string
		method        string
		path          string
		authorization string
		origin        string
		guardHeader   string
		wantStatus    int
	}{
		{name: "assets require authentication", method: http.MethodGet, path: "/", wantStatus: http.StatusUnauthorized},
		{name: "status requires authentication", method: http.MethodGet, path: "/api/status", wantStatus: http.StatusUnauthorized},
		{name: "wrong token", method: http.MethodGet, path: "/api/status", authorization: "Bearer wrong-token", wantStatus: http.StatusUnauthorized},
		{name: "wrong scheme", method: http.MethodGet, path: "/api/status", authorization: "Basic " + token, wantStatus: http.StatusUnauthorized},
		{name: "correct token", method: http.MethodGet, path: "/api/status", authorization: "bearer " + token, wantStatus: http.StatusOK},
		{name: "shutdown requires authentication", method: http.MethodPost, path: "/api/shutdown", wantStatus: http.StatusUnauthorized},
		{name: "guard header alone cannot authorize state changes", method: http.MethodPost, path: "/api/disconnect", guardHeader: "1", wantStatus: http.StatusUnauthorized},
		{name: "token does not bypass guard header", method: http.MethodPost, path: "/api/disconnect", authorization: "Bearer " + token, wantStatus: http.StatusForbidden},
		{name: "token does not bypass origin check", method: http.MethodPost, path: "/api/disconnect", authorization: "Bearer " + token, origin: "https://example.com", guardHeader: "1", wantStatus: http.StatusForbidden},
		{name: "token and guard header authorize state changes", method: http.MethodPost, path: "/api/disconnect", authorization: "Bearer " + token, guardHeader: "1", wantStatus: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			req.Header.Set("Authorization", tt.authorization)
			req.Header.Set("Origin", tt.origin)
			req.Header.Set(dashboardRequestHeader, tt.guardHeader)
			rec := httptest.NewRecorder()
			server.Handler.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if rec.Code == http.StatusUnauthorized && rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatal("missing bearer authentication challenge")
			}
		})
	}
}

func TestLoopbackDashboardWithoutToken(t *testing.T) {
	server, err := (&UIServer{}).newHTTPServer("127.0.0.1:18888", DashboardAccess{})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	server.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
}
