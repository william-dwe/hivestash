package server

import (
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

	"github.com/william-dwe/hivestash/server/internal/usecase"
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
	panelAddr := os.Getenv("HIVESTASH_PANEL_ADDR")
	// One session store, so that the dashboard's sign-in counts on the private address.
	var dashboard usecase.SessionUsecase
	if panelAddr != "" {
		dashboard = usecase.NewSessionUsecase(usecase.SessionLife)
	}
	for _, mode := range []string{"PRIVATE", "PUBLIC"} {
		url := os.Getenv("HIVESTASH_" + mode + "_URL")
		if url == "" {
			continue
		}
		public := mode == "PUBLIC"
		config := Config{
			BaseURL: url, Public: public, PasswordHash: os.Getenv("HIVESTASH_PASSWORD_HASH"),
			Password: os.Getenv("HIVESTASH_OWNER_PASSWORD"),
			Database: filepath.Join(state, strings.ToLower(mode)+".db"),
			Tools:    Tools(db, socket, os.Getenv("HIVESTASH_ALERT_URL")),
		}
		if !public {
			config.Dashboard = dashboard
		}
		router, err := NewRouter(config)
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
	if panelAddr != "" {
		router, err := NewAdminPanelRouter(AdminPanelConfig{Dir: db, Database: filepath.Join(state, "private.db"),
			Password: os.Getenv("HIVESTASH_OWNER_PASSWORD"), PasswordHash: os.Getenv("HIVESTASH_PASSWORD_HASH"),
			URL: os.Getenv("HIVESTASH_PRIVATE_URL"), Socket: socket, Sessions: dashboard})
		if err != nil {
			return fmt.Errorf("panel: %w", err)
		}
		l, err := net.Listen("tcp", panelAddr)
		if err != nil {
			return err
		}
		log.Printf("panel API on %s", l.Addr())
		go func() { fail <- HTTP(router).Serve(l) }()
	}
	return <-fail
}

// Commit runs the only writer of the hivestash-db.
func Commit() error {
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
	return HTTP(NewCommitterRouter(env("HIVESTASH_DB", "/data"), os.Getenv("HIVESTASH_PUSH") == "1",
		os.Getenv("HIVESTASH_ALERT_URL"))).Serve(l)
}
