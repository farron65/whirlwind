package main

import (
	"fmt"
	"slices"
	"time"
)

type Report struct {
	url            string
	totalResponses int
	totalTestTime  time.Duration

	latencies     []time.Duration
	connDurations []time.Duration
	ttfbDurations []time.Duration

	statusCodeDist   map[int]int
	transportErrDist map[string]int
	totalErrors      int
	totalHTTPErrors  int
	elapsed          time.Duration

	N     int
	C     int
	Z     time.Duration
	QPS   int
	ctxOK bool
}

func runReport(r *Report) {
	totalResponses := r.totalResponses
	totalTestTime := r.totalTestTime

	latencies := r.latencies
	connDurations := r.connDurations
	ttfbDurations := r.ttfbDurations

	statusCodeDist := r.statusCodeDist
	transportErrDist := r.transportErrDist
	totalErrors := r.totalErrors
	totalHTTPErrors := r.totalHTTPErrors
	elapsed := r.elapsed

	N := r.N
	C := r.C
	Z := r.Z
	QPS := r.QPS
	ctxOK := r.ctxOK

	var avgLatency time.Duration

	fmt.Printf("Target: %s\n", r.url)

	if Z > 0 {
		fmt.Printf("Config: duration=%v concurrency=%d qps=%d\n\n", Z, C, QPS)
	} else {
		fmt.Printf("Config: requests=%d concurrency=%d qps=%d\n\n", N, C, QPS)
	}

	fmt.Println("--- Summary ---")

	if totalResponses > 0 {
		avgLatency = totalTestTime / time.Duration(totalResponses)

		slices.Sort(latencies)
		slices.Sort(connDurations)
		slices.Sort(ttfbDurations)

		max := latencies[len(latencies)-1]

		p50 := getPercentile(50, latencies)
		p90 := getPercentile(90, latencies)
		p99 := getPercentile(99, latencies)

		connP99 := getPercentile(99, connDurations)
		ttfbP99 := getPercentile(99, ttfbDurations)

		fmt.Printf("Avg latency: %v\n", avgLatency)
		fmt.Println("min:", latencies[0])
		fmt.Println("max:", max)
		fmt.Printf("\np50: %v | p90: %v | p99: %v\n", p50, p90, p99)
		fmt.Printf("connDuration p99: %v (from %d fresh connections) | ttfbDuration p99: %v\n", connP99, len(connDurations), ttfbP99)

		fmt.Println("\n--- Histogram ---")
		bucketWidth := 10 * time.Millisecond
		counts := make([]int, max/bucketWidth+1)

		for _, lat := range latencies {
			idx := lat / bucketWidth
			counts[idx] += 1
		}

		for idx, count := range counts {
			if count > 0 {
				low := time.Duration(idx) * bucketWidth
				high := time.Duration(idx+1) * bucketWidth
				fmt.Printf("%v-%v: %d\n", low, high, count)
			}
		}
	} else {
		fmt.Println("no successful responses (see status codes and errors below)")
	}

	fmt.Println("\nStatus code distribution:")
	keys := make([]int, 0, len(statusCodeDist))
	for code := range statusCodeDist {
		keys = append(keys, code)
	}
	slices.Sort(keys)
	for _, statusCode := range keys {
		fmt.Printf("[%d]: %d\n", statusCode, statusCodeDist[statusCode])
	}

	if len(transportErrDist) > 0 {
		fmt.Println("\nTransport Errors:")
		keys := make([]string, 0, len(transportErrDist))
		for msg := range transportErrDist {
			keys = append(keys, msg)
		}
		slices.Sort(keys)
		for _, errMessage := range keys {
			fmt.Printf("[%s]: %d\n", errMessage, transportErrDist[errMessage])
		}
	}

	fmt.Println("\n--- Result ---")

	if Z == 0 && totalResponses+totalErrors+totalHTTPErrors != N && ctxOK {
		fmt.Printf("unexpected values, successes %d + transport errors %d + HTTP errors %d does not equal %d\n", totalResponses, totalErrors, totalHTTPErrors, N)
	}

	if Z > 0 {
		fmt.Printf("Sent %d requests in %v\n", totalResponses+totalErrors+totalHTTPErrors, elapsed)
	} else {
		fmt.Printf("Total time for %d requests: %v", totalResponses+totalErrors+totalHTTPErrors, elapsed)
		if !ctxOK {
			fmt.Printf(" (interrupted, %d requested)", N)
		}
		fmt.Println()
	}

	fmt.Printf("Transport errors: %d\n", totalErrors)
	fmt.Printf("HTTP errors (>= 400): %d\n", totalHTTPErrors)
}
