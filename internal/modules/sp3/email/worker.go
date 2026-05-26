package email

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

type recipientResolver interface {
	ResolveEmail(ctx context.Context, userID int64) (string, error)
}

// Worker drains sp3_email_outbox on a tick. Construct via NewWorker and call
// .Start (returns a stop function). Single-instance assumption — multi-worker
// would still be safe via SKIP LOCKED but no need for v1.
type Worker struct {
	repo     *Repository
	sender   Sender
	resolve  recipientResolver
	interval time.Duration
	holdoff  time.Duration // give coalescing a chance: only claim rows older than this
	batch    int
}

func NewWorker(repo *Repository, sender Sender, resolve recipientResolver, interval, holdoff time.Duration, batch int) *Worker {
	if batch <= 0 {
		batch = 10
	}
	return &Worker{repo: repo, sender: sender, resolve: resolve, interval: interval, holdoff: holdoff, batch: batch}
}

// Start kicks off the worker loop in a goroutine and returns a cancel function.
func (w *Worker) Start(ctx context.Context) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	go w.loop(ctx)
	return cancel
}

func (w *Worker) loop(ctx context.Context) {
	t := time.NewTicker(w.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.drainOnce(ctx)
		}
	}
}

func (w *Worker) drainOnce(ctx context.Context) {
	rows, err := w.repo.ClaimBatch(ctx, w.batch, w.holdoff)
	if err != nil {
		slog.Warn("email worker: claim failed", "err", err)
		return
	}
	for _, o := range rows {
		switch w.processOne(ctx, o) {
		case sentMark:
			if err := w.repo.MarkSent(ctx, o.ID); err != nil {
				slog.Warn("email worker: mark sent failed", "id", o.ID, "err", err)
			}
		case failMark:
			if err := w.repo.MarkFailed(ctx, o.ID, "send error"); err != nil {
				slog.Warn("email worker: mark failed failed", "id", o.ID, "err", err)
			}
		}
	}
}

type sendMark int

const (
	sentMark sendMark = iota + 1
	failMark
)

func (w *Worker) processOne(ctx context.Context, o Outbox) sendMark {
	to, err := w.resolve.ResolveEmail(ctx, o.ToUserID)
	if err != nil {
		slog.Warn("email worker: resolve email failed", "user_id", o.ToUserID, "err", err)
		return failMark
	}
	err = w.sender.Send(ctx, to, o.Subject, o.BodyText, o.BodyHTML)
	if err == nil || errors.Is(err, ErrDevNoop) {
		return sentMark
	}
	slog.Warn("email worker: send failed", "id", o.ID, "err", err)
	return failMark
}
