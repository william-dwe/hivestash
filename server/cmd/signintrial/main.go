// Command signintrial runs the phase 2 sign-in trial server. It serves no notes.
package main

import (
	"cmp"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/william-dwe/hivestash/server/internal/signin"
)

func main() {
	handler, err := signin.New(signin.Config{
		BaseURL:        os.Getenv("HIVESTASH_BASE_URL"),
		Password:       os.Getenv("HIVESTASH_TRIAL_PASSWORD"),
		ClientID:       os.Getenv("HIVESTASH_CLIENT_ID"),
		ClientRedirect: os.Getenv("HIVESTASH_CLIENT_REDIRECT"),
	})
	if err != nil {
		log.Fatal(err)
	}
	// Loopback only: HTTPS belongs to the proxy in front.
	addr := cmp.Or(os.Getenv("HIVESTASH_ADDR"), "127.0.0.1:8795")
	host, _, err := net.SplitHostPort(addr)
	if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
		log.Fatal("HIVESTASH_ADDR must be a loopback IP and port")
	}
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute}
	log.Printf("sign-in trial on %s", addr)
	log.Fatal(srv.ListenAndServe())
}
