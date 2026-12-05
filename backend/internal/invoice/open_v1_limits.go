package invoice

import (
	"net/http"
	"strconv"
	"sync"
	"time"
)

type openV1Operation uint8

const (
	openV1Read openV1Operation = iota
	openV1Mutation
	openV1Download
	openV1Products
)

type openV1Call struct {
	started   time.Time
	operation openV1Operation
}

// openV1Limiter applies the provider's windows and concurrency limits to this
// process's invoice client. The provider also enforces account and IP limits
// across workers on other nodes.
type openV1Limiter struct {
	mu          sync.Mutex
	started     []openV1Call
	inFlight    int
	downloading bool
	pausedUntil time.Time
}

func (l *openV1Limiter) observeProviderError(upstream *UpstreamError, now time.Time) {
	if upstream.StatusCode != http.StatusTooManyRequests && upstream.StatusCode != http.StatusServiceUnavailable {
		return
	}
	wait := 30 * time.Second
	if seconds, err := strconv.ParseUint(upstream.RetryAfter, 10, 32); err == nil {
		wait = max(wait, time.Duration(seconds)*time.Second)
	} else if retryAt, err := http.ParseTime(upstream.RetryAfter); err == nil {
		wait = max(wait, retryAt.Sub(now))
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if until := now.Add(wait); until.After(l.pausedUntil) {
		l.pausedUntil = until
	}
}

func (l *openV1Limiter) acquire(operation openV1Operation) (func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.acquireLocked(time.Now(), operation)
}

func (l *openV1Limiter) acquireLocked(now time.Time, operation openV1Operation) (func(), error) {
	if wait := l.pausedUntil.Sub(now); wait > 0 {
		return nil, openV1RateLimitError(wait)
	}
	download := operation == openV1Download
	if l.inFlight >= 4 || download && l.downloading {
		return nil, openV1RateLimitError(time.Second)
	}
	cutoff := now.Add(-time.Minute)
	var active, operationCount int
	var oldestMatching time.Time
	for _, call := range l.started {
		if !call.started.After(cutoff) {
			continue
		}
		l.started[active] = call
		active++
		if call.operation == operation {
			if operationCount == 0 {
				oldestMatching = call.started
			}
			operationCount++
		}
	}
	l.started = l.started[:active]
	var wait time.Duration
	if active >= 120 {
		wait = l.started[0].started.Sub(cutoff)
	}
	limit := 0
	switch operation {
	case openV1Mutation:
		limit = 20
	case openV1Download:
		limit = 10
	case openV1Products:
		limit = 30
	}
	if limit > 0 && operationCount >= limit {
		wait = max(wait, oldestMatching.Sub(cutoff))
	}
	if wait > 0 {
		return nil, openV1RateLimitError(wait)
	}
	l.started = append(l.started, openV1Call{started: now, operation: operation})
	l.inFlight++
	if download {
		l.downloading = true
	}
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.inFlight--
		if download {
			l.downloading = false
		}
	}, nil
}

func openV1RateLimitError(wait time.Duration) *UpstreamError {
	seconds := wait / time.Second
	if wait%time.Second > 0 {
		seconds++
	}
	return &UpstreamError{
		StatusCode: http.StatusTooManyRequests,
		Code:       "LOCAL_RATE_LIMITED",
		RetryAfter: strconv.FormatInt(int64(seconds), 10),
		notSent:    true,
	}
}
