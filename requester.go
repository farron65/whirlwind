package main

import (
	"context"
	"io"
	"math"
	"net/http"
	"net/http/httptrace"
	"time"
)

type Result struct {
	duration     time.Duration
	statusCode   int
	err          error
	connDuration time.Duration
	ttfbDuration time.Duration // time from request written to first response byte (server wait time)
	cancelled    bool
}

func makeRequest(ctx context.Context, client *http.Client, url string) Result {

	now := time.Now()

	var connStart time.Time
	var connDuration time.Duration

	var ttfbStart time.Time
	var ttfbDuration time.Duration

	trace := &httptrace.ClientTrace{
		GetConn: func(hostPort string) {
			connStart = time.Now()
		},
		GotConn: func(connInfo httptrace.GotConnInfo) {
			if !connInfo.Reused {
				connDuration = time.Since(connStart)
			} else {
				connDuration = -1
			}
		},
		WroteRequest: func(w httptrace.WroteRequestInfo) {
			ttfbStart = time.Now()
		},
		GotFirstResponseByte: func() {
			ttfbDuration = time.Since(ttfbStart)
		},
	}

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return Result{
			duration:   0,
			statusCode: 0,
			err:        err,
		}
	}

	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))

	resp, err := client.Do(req)

	if err != nil {
		// The request was attempted, so record how long it took to fail:
		// ~0 for a refused connection, the full timeout for a hang.
		return Result{
			duration:   time.Since(now),
			statusCode: 0,
			err:        err,
		}
	}

	// Read the whole body and close it: the response isn't finished until the
	// body is read, and Go only reuses (keep-alive) a connection whose previous
	// response was fully read and closed.
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()

	return Result{
		duration:     time.Since(now),
		statusCode:   resp.StatusCode,
		err:          nil,
		connDuration: connDuration,
		ttfbDuration: ttfbDuration,
	}
}

// getPercentile returns the value at the p-th percentile of latencies,
// which must be sorted in ascending order. It returns 0 if latencies is empty
func getPercentile(p float64, latencies []time.Duration) time.Duration {
	if len(latencies) == 0 {
		return 0
	}

	percentile := math.Floor(p / 100 * float64(len(latencies)))
	return latencies[min(int(percentile), len(latencies)-1)]
}
