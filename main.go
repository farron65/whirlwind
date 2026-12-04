package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"time"
)

func main() {
	flags := parseFlags()

	N := flags.N
	C := flags.C
	Z := flags.Z
	QPS := flags.QPS
	URL := flags.URL

	done := make(chan bool)

	tr := http.DefaultTransport.(*http.Transport).Clone()

	tr.MaxIdleConnsPerHost = min(C, 500)
	tr.MaxIdleConns = 0

	client := &http.Client{
		Timeout:   10 * time.Second,
		Transport: tr,
	}

	statusCodeDist := make(map[int]int)
	transportErrDist := make(map[string]errStats)

	var totalTestTime time.Duration

	latencies := []time.Duration{}
	connDurations := []time.Duration{}
	ttfbDurations := []time.Duration{}

	var wg sync.WaitGroup

	// cancelled on Ctrl+C
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// cancelled on Ctrl+C or after -z
	ctx2, cancel2 := context.WithTimeout(ctx, Z)
	defer cancel2()

	totalResponses := 0
	totalErrors := 0
	totalHTTPErrors := 0
	totalCancelled := 0

	resultChan := make(chan Result, C)
	jobs := make(chan struct{}, N)

	startTime := time.Now()

	var ticker *time.Ticker
	if QPS > 0 {
		ticker = time.NewTicker(time.Duration(1e6/QPS) * time.Microsecond)
		defer ticker.Stop()
	}

	// one job per request; workers pull from this until it's empty
	for range N {
		jobs <- struct{}{}
	}

	// closing lets each worker's range loop end once all jobs are taken
	close(jobs)

	for range C {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if Z > 0 {
				for {
					if QPS > 0 {
						select {
						case <-ticker.C:
							r := makeRequest(ctx2, client, URL)
							if r.err != nil && ctx2.Err() != nil {
								r.cancelled = true
							}
							resultChan <- r
						case <-ctx2.Done():
							return
						}
					} else {
						// Check if the user clicked Ctrl+C
						if ctx2.Err() != nil {
							return
						}
						r := makeRequest(ctx2, client, URL)
						if r.err != nil && ctx2.Err() != nil {
							r.cancelled = true
						}
						resultChan <- r
					}
				}
			}
			for range jobs {
				if QPS > 0 {
					select {
					case <-ticker.C:
						r := makeRequest(ctx, client, URL)
						resultChan <- r
					case <-ctx.Done():
						return
					}
				} else {
					// Check if the deadline is up, then send a request
					if ctx.Err() != nil {
						return
					}
					r := makeRequest(ctx, client, URL)
					resultChan <- r
				}
			}
		}()
	}

	go func() {
		for res := range resultChan {
			if res.cancelled {
				totalCancelled++
			} else if res.err != nil {
				// Transport error: no HTTP response at all (DNS failure, connection
				// refused, timeout) statusCode is 0 here
				totalErrors++
				// Map values aren't addressable, so m[k].count++ won't compile:
				// copy the struct out, update it, store it back.
				s := transportErrDist[res.err.Error()]
				s.count++
				s.total += res.duration
				s.max = max(s.max, res.duration)
				transportErrDist[res.err.Error()] = s
			} else if res.statusCode >= 400 {
				// HTTP error: rejected 4xx or failed 5xx
				// Failing responses are often much faster
				// then real ones, so they are kept out of the latencies
				// otherwise mixing them with p50 would look better than it actually is
				totalHTTPErrors++
				statusCodeDist[res.statusCode]++
			} else {
				// Successful requests go to latencies stats
				totalTestTime += res.duration
				totalResponses++
				statusCodeDist[res.statusCode]++

				latencies = append(latencies, res.duration)

				if res.connDuration != -1 {
					connDurations = append(connDurations, res.connDuration)
				}

				ttfbDurations = append(ttfbDurations, res.ttfbDuration)
			}
		}
		done <- true
	}()

	wg.Wait()
	close(resultChan)
	<-done

	elapsed := time.Since(startTime)

	newReport := Report{
		url:            URL,
		totalResponses: totalResponses,
		totalTestTime:  totalTestTime,

		latencies:     latencies,
		connDurations: connDurations,
		ttfbDurations: ttfbDurations,

		statusCodeDist:   statusCodeDist,
		transportErrDist: transportErrDist,
		totalErrors:      totalErrors,
		totalHTTPErrors:  totalHTTPErrors,
		totalCancelled:   totalCancelled,
		elapsed:          elapsed,

		N:     N,
		C:     C,
		Z:     Z,
		QPS:   QPS,
		ctxOK: ctx.Err() == nil,
	}

	runReport(&newReport)
}
