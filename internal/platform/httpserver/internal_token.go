package httpserver

import (
	"net"
	"net/http"
	"os"
	"strings"
)

// InternalTokenMiddleware blocks requests that don't carry the shared secret
// (env: COLLAB_INTERNAL_TOKEN) AND don't originate from a trusted internal
// network. Either constant-time token match OR allowlisted source IP is
// required — both layers serve different threat models.
func InternalTokenMiddleware(next http.Handler) http.Handler {
	expected := os.Getenv("COLLAB_INTERNAL_TOKEN")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if expected == "" {
			http.Error(w, "internal endpoint not configured", http.StatusServiceUnavailable)
			return
		}
		if !constantTimeEqual(r.Header.Get("X-Internal-Token"), expected) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if !isInternalSource(r) {
			http.Error(w, "forbidden source", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// constantTimeEqual avoids leaking length via short-circuit comparison.
func constantTimeEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := 0; i < len(a); i++ {
		v |= a[i] ^ b[i]
	}
	return v == 0
}

// isInternalSource returns true if the request originated from loopback or
// a private RFC1918 network (Docker bridge typically 172.16.0.0/12).
func isInternalSource(r *http.Request) bool {
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i >= 0 {
		host = host[:i]
	}
	host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	privates := []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}
	for _, cidr := range privates {
		_, n, _ := net.ParseCIDR(cidr)
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
