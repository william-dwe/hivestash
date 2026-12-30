package main

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/william-dwe/hivestash/server/internal/committer"
	"github.com/william-dwe/hivestash/server/internal/panel"
	"github.com/william-dwe/hivestash/server/internal/signin"
	"github.com/william-dwe/hivestash/server/internal/tools"
)

func env(name, fallback string) string { return cmp.Or(os.Getenv(name), fallback) }

func server(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute}
}

// serve runs the MCP tools and sign-in. Each address has its own sign-in records,
// so a token for one is refused by the other.
func serve() error {
	db := env("HIVESTASH_DB", "/data")
	state := env("HIVESTASH_STATE", "/state")
	saver := committer.Client{Socket: env("HIVESTASH_SOCKET", "/run/hivestash/committer.sock")}
	fail := make(chan error)
	started := 0
	for _, mode := range []string{"PRIVATE", "PUBLIC"} {
		url := os.Getenv("HIVESTASH_" + mode + "_URL")
		if url == "" {
			continue
		}
		public := mode == "PUBLIC"
		handler, err := signin.New(signin.Config{
			BaseURL: url, Public: public, PasswordHash: os.Getenv("HIVESTASH_PASSWORD_HASH"),
			Password: os.Getenv("HIVESTASH_OWNER_PASSWORD"),
			Database: filepath.Join(state, strings.ToLower(mode)+".db"),
			Tools:    tools.Register(db, saver),
		})
		if err != nil {
			return fmt.Errorf("%s address: %w", strings.ToLower(mode), err)
		}
		port := map[bool]string{false: ":8795", true: ":8796"}[public]
		l, err := net.Listen("tcp", env("HIVESTASH_"+mode+"_ADDR", "127.0.0.1"+port))
		if err != nil {
			return err
		}
		started++
		log.Printf("%s address %s on %s", strings.ToLower(mode), url, l.Addr())
		go func() { fail <- server(handler).Serve(l) }()
	}
	if started == 0 {
		return errors.New("set HIVESTASH_PRIVATE_URL, HIVESTASH_PUBLIC_URL or both")
	}
	// The panel API is for the web container only. Never publish this port.
	if addr := os.Getenv("HIVESTASH_PANEL_ADDR"); addr != "" {
		handler, err := panel.New(panel.Config{Dir: db, Database: filepath.Join(state, "private.db"),
			Password: os.Getenv("HIVESTASH_OWNER_PASSWORD"), PasswordHash: os.Getenv("HIVESTASH_PASSWORD_HASH")})
		if err != nil {
			return fmt.Errorf("panel: %w", err)
		}
		l, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}
		log.Printf("panel API on %s", l.Addr())
		go func() { fail <- server(handler).Serve(l) }()
	}
	return <-fail
}

// commit runs the only writer of the hivestash-db.
func commit() error {
	c := &committer.Committer{Dir: env("HIVESTASH_DB", "/data"), Push: os.Getenv("HIVESTASH_PUSH") == "1"}
	if url := os.Getenv("HIVESTASH_ALERT_URL"); url != "" {
		h := &http.Client{Timeout: 10 * time.Second}
		c.Alert = func(msg string) {
			res, err := h.Post(url, "text/plain", strings.NewReader("Hivestash: "+msg))
			if err != nil {
				log.Print("the alert could not be sent")
				return
			}
			res.Body.Close()
		}
	}
	socket := env("HIVESTASH_SOCKET", "/run/hivestash/committer.sock")
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	l, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	if err := os.Chmod(socket, 0o660); err != nil {
		return err
	}
	log.Printf("committer on %s", socket)
	return server(c.Handler()).Serve(l)
}

// hashPassword reads one line from standard input, so it stays out of the shell history.
func hashPassword() error {
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if line = strings.TrimRight(line, "\r\n"); line == "" && err != nil {
		return err
	}
	h, err := signin.HashPassword(line)
	if err == nil {
		fmt.Println(h)
	}
	return err
}
