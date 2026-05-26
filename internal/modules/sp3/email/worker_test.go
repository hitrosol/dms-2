package email

import (
	"context"
	"errors"
	"sync"
	"testing"
)

type stubSender struct {
	mu       sync.Mutex
	calls    int
	failOnce bool
}

func (s *stubSender) Send(ctx context.Context, to, subject, bodyText string, bodyHTML *string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if s.failOnce {
		s.failOnce = false
		return errors.New("smtp transient")
	}
	return nil
}

// Lookup is a stand-in for the recipient-resolver the real worker uses.
type stubResolver struct{}

func (stubResolver) ResolveEmail(ctx context.Context, userID int64) (string, error) {
	return "user@example.com", nil
}

func TestWorker_ProcessOne_Success(t *testing.T) {
	s := &stubSender{}
	w := &Worker{sender: s, resolve: stubResolver{}, holdoff: 0}
	o := Outbox{ID: 1, ToUserID: 99, Subject: "hi", BodyText: "world"}
	mark, err := w.processOne(context.Background(), o)
	if mark != sentMark || s.calls != 1 {
		t.Fatalf("expected sentMark + 1 call, got %v calls=%d err=%v", mark, s.calls, err)
	}
}

func TestWorker_ProcessOne_Retry(t *testing.T) {
	s := &stubSender{failOnce: true}
	w := &Worker{sender: s, resolve: stubResolver{}, holdoff: 0}
	o := Outbox{ID: 1, ToUserID: 99, Subject: "hi", BodyText: "world"}
	mark, perr := w.processOne(context.Background(), o)
	if mark != failMark {
		t.Fatalf("expected failMark on transient error, got %v", mark)
	}
	if perr == nil {
		t.Fatal("expected non-nil error on transient failure")
	}
}

func TestWorker_ProcessOne_DevNoopMarksSent(t *testing.T) {
	w := &Worker{sender: NewSender(SMTPConfig{}), resolve: stubResolver{}, holdoff: 0}
	o := Outbox{ID: 1, ToUserID: 99, Subject: "hi", BodyText: "world"}
	mark, _ := w.processOne(context.Background(), o)
	if mark != sentMark {
		t.Fatalf("dev-noop should mark sent, got %v", mark)
	}
}

// Compile-time assert that test-side stubs satisfy the interfaces the worker
// expects. Helps catch signature drift early.
var _ Sender = (*stubSender)(nil)
var _ recipientResolver = stubResolver{}

