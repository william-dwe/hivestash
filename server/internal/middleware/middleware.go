// Package middleware wraps HTTP handlers.
package middleware

import (
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Logged records method, path and status. Never the query, which can carry codes.
func Logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &recorder{w, 200}
		next.ServeHTTP(rec, r)
		log.Printf("%s %q %d %q", r.Method, r.URL.Path, rec.status, r.UserAgent())
	})
}

// NoteSized refuses a request too large to hold an allowed note. Both limits are asked for each
// time, since the owner can change the configuration.
func NoteSized(next http.Handler, limits func() (note, request int64, err error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		note, request, err := limits()
		if err != nil {
			log.Print(err)
			http.Error(w, "the knowledge base cannot be read", http.StatusInternalServerError)
			return
		}
		if r.ContentLength > request {
			http.Error(w, fmt.Sprintf("the request is too large; a note holds at most %d bytes", note), http.StatusRequestEntityTooLarge)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, request) // for a request that does not state its length
		next.ServeHTTP(w, r)
	})
}

// Limited is a single token bucket for a public address: rate per second, burst at most.
func Limited(next http.Handler, rate, burst float64) http.Handler {
	var mu sync.Mutex
	tokens, last := burst, time.Now()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		now := time.Now()
		tokens, last = min(burst, tokens+now.Sub(last).Seconds()*rate), now
		ok := tokens >= 1
		if ok {
			tokens--
		}
		mu.Unlock()
		if !ok {
			http.Error(w, "too many requests", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}
