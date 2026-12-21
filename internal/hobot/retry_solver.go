package hobot

import (
	"context"
	"errors"
	"net/url"
	"time"
)

// retryingSolver повторяет Solve при неудаче: проход Cloudflare недетерминирован,
// одна попытка может таймаутиться, а следующая — пройти.
type retryingSolver struct {
	onAttempt func(int, int)
	onResult  func(int, error)
	inner     PassSolver
	attempts  int
	delay     time.Duration
}

func newRetryingSolver(inner PassSolver, attempts int, delay time.Duration) *retryingSolver {
	if attempts < 1 {
		attempts = 1
	}
	return &retryingSolver{inner: inner, attempts: attempts, delay: delay}
}

func (s *retryingSolver) Solve(ctx context.Context, rawURL string, proxy *url.URL) (Pass, error) {
	var lastErr error
	for attempt := 0; attempt < s.attempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return Pass{}, err
		}
		if s.onAttempt != nil {
			s.onAttempt(attempt+1, s.attempts)
		}
		pass, err := s.inner.Solve(ctx, rawURL, proxy)
		if s.onResult != nil {
			s.onResult(attempt+1, err)
		}
		if err == nil {
			return pass, nil
		}
		if ctx.Err() != nil {
			return Pass{}, ctx.Err()
		}
		var failure *solverError
		if !errors.As(err, &failure) || !failure.temporary {
			return Pass{}, err
		}
		lastErr = err
		if attempt < s.attempts-1 {
			if waitErr := waitUntil(ctx, time.Now().Add(s.delay)); waitErr != nil {
				return Pass{}, waitErr
			}
		}
	}
	return Pass{}, lastErr
}
