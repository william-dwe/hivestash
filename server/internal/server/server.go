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
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

func env(name, fallback string) string { return cmp.Or(os.Getenv(name), fallback) }

// HTTP returns a server with timeouts for h.
func HTTP(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute}
}

// address is one sign-in address and where it listens.
type address struct {
	name, listen string
	config       Config
}

// wiring is what Serve runs. A nil panel means no panel API.
type wiring struct {
	addresses   []address
	panel       *AdminPanelConfig
	panelListen string
}

// wire reads the environment and decides what gets what. It opens nothing.
func wire() wiring {
	db := env("HIVESTASH_DB", "/data")
	state := env("HIVESTASH_STATE", "/state")
	socket := env("HIVESTASH_SOCKET", "/run/hivestash/committer.sock")
	var w wiring
	// One session store, so that the dashboard's sign-in counts on the private address.
	var dashboard usecase.SessionUsecase
	if w.panelListen = os.Getenv("HIVESTASH_PANEL_ADDR"); w.panelListen != "" {
		dashboard = usecase.NewDashboardSessions()
		w.panel = &AdminPanelConfig{Dir: db, Database: filepath.Join(state, "private.db"),
			Password: os.Getenv("HIVESTASH_OWNER_PASSWORD"), PasswordHash: os.Getenv("HIVESTASH_PASSWORD_HASH"),
			URL: os.Getenv("HIVESTASH_PRIVATE_URL"), Socket: socket, Sessions: dashboard,
			Approvals: filepath.Join(state, approvedSkills)}
	}
	for _, mode := range []string{"PRIVATE", "PUBLIC"} {
		url := os.Getenv("HIVESTASH_" + mode + "_URL")
		if url == "" {
			continue
		}
		public := mode == "PUBLIC"
		config := Config{
			BaseURL: url, Public: public, PasswordHash: os.Getenv("HIVESTASH_PASSWORD_HASH"),
			Password:  os.Getenv("HIVESTASH_OWNER_PASSWORD"),
			Database:  filepath.Join(state, strings.ToLower(mode)+".db"),
			Tools:     Tools(db, socket, os.Getenv("HIVESTASH_ALERT_URL"), filepath.Join(state, approvedSkills)),
			NoteLimit: repository.NewHivestashDBReader(db).MaxBytes,
			Assets:    repository.NewHivestashDBReader(db).Assets,
		}
		if !public {
			config.Dashboard = dashboard
		}
		port := map[bool]string{false: ":8795", true: ":8796"}[public]
		w.addresses = append(w.addresses, address{name: strings.ToLower(mode),
			listen: env("HIVESTASH_"+mode+"_ADDR", "127.0.0.1"+port), config: config})
	}
	return w
}

// Serve runs the MCP tools and sign-in, configured by the environment. Each address
// has its own sign-in records, so a token for one is refused by the other.
func Serve() error {
	w := wire()
	fail := make(chan error)
	for _, a := range w.addresses {
		router, err := NewRouter(a.config)
		if err != nil {
			return fmt.Errorf("%s address: %w", a.name, err)
		}
		l, err := net.Listen("tcp", a.listen)
		if err != nil {
			return err
		}
		log.Printf("%s address %s on %s", a.name, a.config.BaseURL, l.Addr())
		go func() { fail <- HTTP(router).Serve(l) }()
	}
	if len(w.addresses) == 0 {
		return errors.New("set HIVESTASH_PRIVATE_URL, HIVESTASH_PUBLIC_URL or both")
	}
	// The panel API is for the web container only. Never publish this port.
	if w.panel != nil {
		router, err := NewAdminPanelRouter(*w.panel)
		if err != nil {
			return fmt.Errorf("panel: %w", err)
		}
		l, err := net.Listen("tcp", w.panelListen)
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
