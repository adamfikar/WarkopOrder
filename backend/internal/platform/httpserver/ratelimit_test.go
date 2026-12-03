package httpserver

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

func TestRateLimiterConcurrency(t *testing.T) {
	rl := NewRateLimiter(10)
	handler := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	var allowed int32
	var rejected int32
	var wg sync.WaitGroup

	for i := 0; i < 25; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodGet, "/api/v1/public/menu", nil)
			req.RemoteAddr = "192.168.1.50:12345"
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code == http.StatusOK {
				atomic.AddInt32(&allowed, 1)
			} else if rec.Code == http.StatusTooManyRequests {
				atomic.AddInt32(&rejected, 1)
			}
		}()
	}
	wg.Wait()

	if allowed != 10 {
		t.Fatalf("expected exactly 10 allowed requests, got %d", allowed)
	}
	if rejected != 15 {
		t.Fatalf("expected exactly 15 rate-limited requests, got %d", rejected)
	}
}
