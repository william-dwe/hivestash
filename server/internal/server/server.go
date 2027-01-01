package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/william-dwe/hivestash/server/internal/repository"
)

func env(name, fallback string) string { return cmp.Or(os.Getenv(name), fallback) }

// HTTP returns a server with timeouts for h.
func HTTP(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute}
}

// Serve runs the MCP tools and sign-in, configured by the environment. Each address
// has its own sign-in records, so a token for one is refused by the other.
func Serve() error {
	db := env("HIVESTASH_DB", "/data")
	state := env("HIVESTASH_STATE", "/state")
	socket := env("HIVESTASH_SOCKET", "/run/hivestash/committer.sock")
	fail := make(chan error)
	started := 0
	for _, mode := range []string{"PRIVATE", "PUBLIC"} {
		url := os.Getenv("HIVESTASH_" + mode + "_URL")
		if url == "" {
			continue
		}
		public := mode == "PUBLIC"
		router, err := NewRouter(Config{
			BaseURL: url, Public: public, PasswordHash: os.Getenv("HIVESTASH_PASSWORD_HASH"),
			Password:  os.Getenv("HIVESTASH_OWNER_PASSWORD"),
			Database:  filepath.Join(state, strings.ToLower(mode)+".db"),
			Tools:     Tools(db, socket, os.Getenv("HIVESTASH_ALERT_URL")),
			NoteLimit: repository.NewHivestashDBReader(db).MaxBytes,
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
		go func() { fail <- HTTP(router).Serve(l) }()
	}
	if started == 0 {
		return errors.New("set HIVESTASH_PRIVATE_URL, HIVESTASH_PUBLIC_URL or both")
	}
	// The panel API is for the web container only. Never publish this port.
	if addr := os.Getenv("HIVESTASH_PANEL_ADDR"); addr != "" {
		router, err := NewAdminPanelRouter(AdminPanelConfig{Dir: db, Database: filepath.Join(state, "private.db"),
			Password: os.Getenv("HIVESTASH_OWNER_PASSWORD"), PasswordHash: os.Getenv("HIVESTASH_PASSWORD_HASH"),
			URL: os.Getenv("HIVESTASH_PRIVATE_URL"), Socket: socket})
		if err != nil {
			return fmt.Errorf("panel: %w", err)
		}
		l, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}
		log.Printf("panel API on %s", l.Addr())
		go func() { fail <- HTTP(router).Serve(l) }()
	}
	return <-fail
}

// Commit runs the only writer of the hivestash-db. It refuses to start beside another one.
func Commit() error {
	socket := env("HIVESTASH_SOCKET", "/run/hivestash/committer.sock")
	// First of all: until the database is ours, nothing may be changed, the socket included.
	notes, err := repository.OpenHivestashDBWriter(context.Background(), env("HIVESTASH_DB", "/data"))
	if err != nil {
		return fmt.Errorf("committer: %w", err)
	}
	defer notes.Close()
	if c, err := net.Dial("unix", socket); err == nil {
		c.Close()
		return fmt.Errorf("committer: another one, for another database, is listening on %s", socket)
	}
	// This recovers what an earlier one left unfinished, before any request can arrive.
	router := NewCommitterRouter(notes, os.Getenv("HIVESTASH_PUSH") == "1", os.Getenv("HIVESTASH_ALERT_URL"))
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
	return HTTP(router).Serve(l)
}
