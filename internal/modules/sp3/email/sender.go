package email

import (
	"context"
	"fmt"
	"log/slog"
	"net/smtp"
	"strings"
	"time"
)

// Sender abstracts the actual delivery so tests can stub.
type Sender interface {
	Send(ctx context.Context, to, subject, bodyText string, bodyHTML *string) error
}

// SMTPConfig is the env-driven SMTP transport. Empty Host = dev noop.
type SMTPConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	From     string
	UseTLS   bool
}

type smtpSender struct{ cfg SMTPConfig }

func NewSender(cfg SMTPConfig) Sender { return &smtpSender{cfg: cfg} }

func (s *smtpSender) Send(ctx context.Context, to, subject, bodyText string, bodyHTML *string) error {
	if s.cfg.Host == "" {
		slog.Info("email noop", "to", to, "subject", subject)
		return ErrDevNoop
	}
	from := s.cfg.From
	if from == "" {
		from = "noreply@dms.local"
	}
	addr := fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.Port)
	var auth smtp.Auth
	if s.cfg.User != "" {
		auth = smtp.PlainAuth("", s.cfg.User, s.cfg.Password, s.cfg.Host)
	}
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + to + "\r\n")
	b.WriteString("Subject: " + subject + "\r\n")
	if bodyHTML != nil {
		b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/html; charset=utf-8\r\n\r\n")
		b.WriteString(*bodyHTML)
	} else {
		b.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
		b.WriteString(bodyText)
	}
	// Bound the send so a wedged SMTP host can't pin the worker.
	sendCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	type result struct{ err error }
	done := make(chan result, 1)
	go func() {
		done <- result{err: smtp.SendMail(addr, auth, from, []string{to}, []byte(b.String()))}
	}()
	select {
	case r := <-done:
		return r.err
	case <-sendCtx.Done():
		return fmt.Errorf("smtp send timeout after 30s: %w", sendCtx.Err())
	}
}

// ErrDevNoop signals that no SMTP host was configured. Worker treats this as
// "sent" so the row drains; no SMTP I/O actually happens.
var ErrDevNoop = fmt.Errorf("dev-noop")
