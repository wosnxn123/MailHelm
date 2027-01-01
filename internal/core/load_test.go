package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Opt in with MAILHELM_LOAD_SECONDS. Uses the same ingestion and SMTP paths as
// the running gateway. A fixed arrival schedule makes overload visible.
func TestSustainedDelivery(t *testing.T) {
	seconds, _ := strconv.Atoi(os.Getenv("MAILHELM_LOAD_SECONDS"))
	if seconds <= 0 {
		t.Skip("set MAILHELM_LOAD_SECONDS for the local end-to-end load test")
	}
	rate := 30
	if n, _ := strconv.Atoi(os.Getenv("MAILHELM_LOAD_RATE")); n > 0 {
		rate = n
	}
	h := fixture(t)
	dst := startSink(t, "normal")
	h.addProvider(dst, 1, 0)
	ctx, stop := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() { h.s.RunWorkers(ctx); close(finished) }()
	defer func() { stop(); <-finished }()
	body := jsonBytes(submitInput{From: "load@team.example", To: []string{"sink@to.example"}, Subject: "MailHelm benchmark", Text: strings.Repeat("hello from MailHelm\n", 474)})
	var errors, queued atomic.Int64
	var wg sync.WaitGroup
	delays := make([]time.Duration, seconds*rate)
	ids := make([]string, len(delays))
	sem := make(chan struct{}, 32)
	start := time.Now()
	for i := range delays {
		time.Sleep(time.Until(start.Add(time.Second * time.Duration(i) / time.Duration(rate))))
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			req, err := http.NewRequest("POST", h.http.URL+"/api/v1/send", bytes.NewReader(body))
			if err != nil {
				errors.Add(1)
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+h.key)
			req.Header.Set("Idempotency-Key", fmt.Sprintf("sample-%d", i))
			before := time.Now()
			res, err := h.browser.Do(req)
			if err != nil {
				errors.Add(1)
				return
			}
			defer res.Body.Close()
			raw, err := io.ReadAll(res.Body)
			delays[i] = time.Since(before)
			var result struct {
				ID string `json:"id"`
			}
			if err != nil || res.StatusCode != 202 || json.Unmarshal(raw, &result) != nil || result.ID == "" {
				errors.Add(1)
				return
			}
			ids[i] = result.ID
			queued.Add(1)
		})
		if i != 0 && i%(rate*60) == 0 {
			t.Logf("elapsed=%s queued=%d received=%d errors=%d", time.Since(start).Round(time.Second), queued.Load(), dst.count.Load(), errors.Load())
		}
	}
	wg.Wait()
	elapsed := time.Since(start)
	until := time.Now().Add(45 * time.Second)
	var accepted int
	for {
		if err := h.s.db.QueryRow(ctx, "SELECT count(*) FROM deliveries WHERE accepted_at IS NOT NULL").Scan(&accepted); err != nil {
			t.Fatal(err)
		}
		if accepted >= int(queued.Load()) || time.Now().After(until) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	var sizeAvg int
	if err := h.s.db.QueryRow(ctx, "SELECT avg(size_bytes)::int FROM messages").Scan(&sizeAvg); err != nil {
		t.Fatal(err)
	}
	rows, err := h.s.db.Query(ctx, "SELECT message_id FROM deliveries WHERE status='accepted'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			t.Fatal(err)
		}
		seen[key] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, key := range ids {
		if !seen[key] {
			t.Fatalf("missing delivery for message %q", key)
		}
		delete(seen, key)
	}
	slices.Sort(delays)
	p95 := delays[len(delays)*95/100]
	t.Logf("duration=%s rate=%.2f/s avg_bytes=%d submitted=%d accepted=%d sink=%d errors=%d p50=%s p95=%s p99=%s max=%s drain=%s",
		elapsed.Round(time.Millisecond), float64(queued.Load())/elapsed.Seconds(), sizeAvg, queued.Load(), accepted, dst.count.Load(), errors.Load(), delays[len(delays)/2], p95, delays[len(delays)*99/100], delays[len(delays)-1], (time.Since(start) - elapsed).Round(time.Millisecond))
	if len(seen) > 0 || errors.Load() != 0 || accepted != len(delays) || int(dst.count.Load()) != accepted || p95 >= 200*time.Millisecond {
		t.Fatal("delivery or latency target missed")
	}
}
