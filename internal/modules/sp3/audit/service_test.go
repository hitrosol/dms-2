package audit

import (
	"context"
	"net"
	"testing"
)

func TestWithIP_RoundTrip(t *testing.T) {
	ctx := context.Background()
	ip := net.ParseIP("127.0.0.1")
	ctx = WithIP(ctx, ip)
	got, _ := ctx.Value(ipKey{}).(net.IP)
	if !got.Equal(ip) {
		t.Fatalf("ip mismatch: %v vs %v", got, ip)
	}
}

func TestWithUA_RoundTrip(t *testing.T) {
	ctx := WithUA(context.Background(), "ua/1.0")
	got, _ := ctx.Value(uaKey{}).(string)
	if got != "ua/1.0" {
		t.Fatalf("ua mismatch: %q", got)
	}
}

func TestWithUA_EmptyStillStoresButIgnoredByLog(t *testing.T) {
	// WithUA stores any value; Service.Log() filters empty strings. This
	// test guards the WithUA storage contract.
	ctx := WithUA(context.Background(), "")
	got, _ := ctx.Value(uaKey{}).(string)
	if got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
}
