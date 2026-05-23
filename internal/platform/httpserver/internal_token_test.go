package httpserver

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestInternalTokenMiddleware(t *testing.T) {
	os.Setenv("COLLAB_INTERNAL_TOKEN", "secret")
	defer os.Unsetenv("COLLAB_INTERNAL_TOKEN")

	h := InternalTokenMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	cases := []struct {
		name       string
		token      string
		remoteAddr string
		wantStatus int
	}{
		{"valid token from loopback", "secret", "127.0.0.1:55555", 200},
		{"valid token from docker net", "secret", "172.20.0.5:55555", 200},
		{"bad token", "wrong", "127.0.0.1:55555", 403},
		{"empty token", "", "127.0.0.1:55555", 403},
		{"valid token from public IP", "secret", "8.8.8.8:55555", 403},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/", nil)
			req.Header.Set("X-Internal-Token", c.token)
			req.RemoteAddr = c.remoteAddr
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			if rr.Code != c.wantStatus {
				t.Errorf("status = %d, want %d", rr.Code, c.wantStatus)
			}
		})
	}
}
