package client

import (
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// DashboardAccess opts into remote binds and configures bearer authentication.
type DashboardAccess struct {
	AllowRemote bool
	Token       string
}

// ListenAddress validates the dashboard bind and resolves localhost to a loopback literal.
func (a DashboardAccess) ListenAddress(addr string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("invalid dashboard address: %w", err)
	}
	if !a.AllowRemote && !isLoopbackDashboardHost(host) {
		return "", fmt.Errorf("non-loopback dashboard address %q requires -http-allow-remote and LAGVEX_HTTP_TOKEN", addr)
	}
	if a.AllowRemote && a.Token == "" {
		return "", fmt.Errorf("remote dashboard mode requires LAGVEX_HTTP_TOKEN")
	}
	if a.Token != "" && strings.TrimSpace(a.Token) == "" {
		return "", fmt.Errorf("dashboard bearer token must not be blank")
	}
	if strings.EqualFold(host, "localhost") {
		return net.JoinHostPort("127.0.0.1", port), nil
	}
	return addr, nil
}

func isLoopbackDashboardHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

func withDashboardToken(next http.Handler, token string) http.Handler {
	if token == "" {
		return next
	}
	want := sha256.Sum256([]byte(token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, credential, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		got := sha256.Sum256([]byte(credential))
		if !strings.EqualFold(scheme, "Bearer") || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
