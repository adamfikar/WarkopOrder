package handler

import (
	"net/http"
	"sync"

	"warkoporder/internal/app"
)

var (
	once sync.Once
	h    http.Handler
)

// Handler is the Vercel Go Serverless Function entrypoint.
func Handler(w http.ResponseWriter, r *http.Request) {
	once.Do(func() {
		h = app.MustNewHandler()
	})
	h.ServeHTTP(w, r)
}
