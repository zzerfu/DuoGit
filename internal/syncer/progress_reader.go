package syncer

import (
	"context"
	"io"
	"time"

	"duogit/internal/domain"
)

// ProgressCallback reports cumulative bytes transferred, expected total size (<=0 if unknown),
// and average throughput in bytes per second.
type ProgressCallback func(transferred, total, speedBps int64)

// ProgressReader wraps an io.Reader to report streaming byte progress and honor context cancellation.
type ProgressReader struct {
	ctx         context.Context
	r           io.Reader
	total       int64
	transferred int64
	startedAt   time.Time
	lastEmit    time.Time
	minInterval time.Duration
	cb          ProgressCallback
}

// NewProgressReader constructs a ProgressReader emitting throttled updates (default 150ms).
func NewProgressReader(ctx context.Context, r io.Reader, total int64, cb ProgressCallback) *ProgressReader {
	now := time.Now()
	return &ProgressReader{
		ctx:         ctx,
		r:           r,
		total:       total,
		startedAt:   now,
		lastEmit:    now,
		minInterval: 150 * time.Millisecond,
		cb:          cb,
	}
}

func (pr *ProgressReader) Read(p []byte) (int, error) {
	if pr.ctx != nil {
		if err := pr.ctx.Err(); err != nil {
			return 0, domain.ErrCancelled
		}
	}
	n, err := pr.r.Read(p)
	if n > 0 {
		pr.transferred += int64(n)
		now := time.Now()
		if pr.cb != nil && (now.Sub(pr.lastEmit) >= pr.minInterval || err == io.EOF) {
			pr.emit(now)
		}
	}
	if err == io.EOF {
		pr.Finish()
	}
	return n, err
}

// Finish emits a final progress snapshot if a callback is configured.
func (pr *ProgressReader) Finish() {
	if pr.cb != nil {
		pr.emit(time.Now())
	}
}

// Transferred returns total bytes read so far.
func (pr *ProgressReader) Transferred() int64 {
	return pr.transferred
}

func (pr *ProgressReader) emit(now time.Time) {
	elapsed := now.Sub(pr.startedAt).Seconds()
	var speed int64
	if elapsed > 0.001 {
		speed = int64(float64(pr.transferred) / elapsed)
	}
	pr.lastEmit = now
	pr.cb(pr.transferred, pr.total, speed)
}
