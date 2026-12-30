// Package committer is the only writer of a hivestash-db. It runs no model.
package committer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/william-dwe/hivestash/server/internal/secrets"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

// Note is a captured note. Author comes from the sign-in, never from the agent's text.
type Note struct {
	Text       string `json:"text"`
	Source     string `json:"source"`
	Author     string `json:"author"`
	Sensitive  bool   `json:"sensitive"`
	RequestKey string `json:"request_key"`
}

// Saver saves a note and returns its id.
type Saver interface {
	Save(context.Context, Note) (string, error)
}

// Committer writes to the clone in Dir.
type Committer struct {
	Dir   string
	Push  bool         // push to origin after each commit
	Alert func(string) // told about failures; nil only logs
	mu    sync.Mutex
}

// ErrRefused marks a note that must not be saved.
var ErrRefused = errors.New("refused")

func (c *Committer) git(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", c.Dir, "-c", "user.name=hivestash-committer",
		"-c", "user.email=committer@hivestash.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %w: %s", args[0], err, out)
	}
	return nil
}

func (c *Committer) alert(msg string) {
	log.Print("ALERT: ", msg)
	if c.Alert != nil {
		c.Alert(msg)
	}
}

// existing finds a note this author already saved under the same request key.
func (c *Committer) existing(n Note) string {
	if n.RequestKey == "" {
		return ""
	}
	inbox, _ := filepath.Glob(filepath.Join(c.Dir, "inbox", "*.meta.json"))
	for _, p := range inbox {
		var m vault.Capture
		if b, err := os.ReadFile(p); err == nil && json.Unmarshal(b, &m) == nil && m.Author == n.Author && m.RequestKey == n.RequestKey {
			return strings.TrimSuffix(filepath.Base(p), ".md.meta.json")
		}
	}
	raw, _ := filepath.Glob(filepath.Join(c.Dir, "raw", "*.meta.json"))
	for _, p := range raw {
		var m vault.Meta
		if b, err := os.ReadFile(p); err == nil && json.Unmarshal(b, &m) == nil {
			for _, k := range m.Captures {
				if k.Author == n.Author && k.RequestKey == n.RequestKey {
					return strings.TrimSuffix(filepath.Base(p), ".meta.json")
				}
			}
		}
	}
	return ""
}

// Save scans the note, writes it to inbox/ and commits just those two files.
func (c *Committer) Save(ctx context.Context, n Note) (string, error) {
	cfg, err := vault.LoadConfig(c.Dir)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(n.Text) == "" || n.Author == "" || n.Source == "" {
		return "", fmt.Errorf("%w: text, source and author are required", ErrRefused)
	}
	if int64(len(n.Text)) > cfg.MaxAttachmentBytes {
		return "", fmt.Errorf("%w: the note is too large", ErrRefused)
	}
	if found := secrets.Scan([]byte(n.Text + "\n" + n.Source + "\n" + n.Author + "\n" + n.RequestKey)); len(found) > 0 {
		return "", fmt.Errorf("%w: looks like it holds a password or key (%s)", ErrRefused, strings.Join(found, "; "))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if id := c.existing(n); id != "" {
		return id, nil
	}
	now := time.Now()
	id := vault.NewID(now)
	meta := vault.Capture{Source: n.Source, Author: n.Author, Date: now.Format("2006-01-02"), Sensitivity: "normal", RequestKey: n.RequestKey}
	if n.Sensitive {
		meta.Sensitivity = "sensitive"
	}
	m, err := json.Marshal(meta)
	if err != nil {
		return "", err
	}
	note := "inbox/" + id + ".md"
	files := []string{note + ".meta.json", note} // metadata first: a note is never seen without it
	for i, data := range [][]byte{m, []byte(n.Text)} {
		if err := os.WriteFile(filepath.Join(c.Dir, files[i]), data, 0o640); err != nil {
			return "", err
		}
	}
	err = c.git(ctx, append([]string{"add", "--"}, files...)...)
	if err == nil {
		// Our own scan ran above; the hook would also refuse notes while any page is invalid.
		err = c.git(ctx, append([]string{"commit", "--no-verify", "-q", "-m", "capture " + id, "--"}, files...)...)
	}
	if err != nil {
		c.alert("a captured note was written but not committed")
		return "", err
	}
	if c.Push {
		go c.push()
	}
	return id, nil
}

func (c *Committer) push() {
	c.mu.Lock()
	defer c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := c.git(ctx, "push", "-q", "origin", "HEAD"); err != nil {
		log.Print(err)
		c.alert("the push of hivestash-db failed")
	}
}

// Handler serves POST /capture, for the socket the other containers reach.
func (c *Committer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /capture", func(w http.ResponseWriter, r *http.Request) {
		var n Note
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20)).Decode(&n)
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		id, err := c.Save(r.Context(), n)
		switch {
		case errors.Is(err, ErrRefused):
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		case err != nil:
			log.Print(err)
			http.Error(w, "could not save", http.StatusInternalServerError)
		default:
			fmt.Fprint(w, id)
		}
	})
	return mux
}

// Client talks to a committer over its Unix socket.
type Client struct{ Socket string }

// Save sends the note to the committer.
func (c Client) Save(ctx context.Context, n Note) (string, error) {
	body, err := json.Marshal(n)
	if err != nil {
		return "", err
	}
	h := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", c.Socket)
		}}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://committer/capture", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	res, err := h.Do(req)
	if err != nil {
		return "", errors.New("the committer is not reachable")
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, 4<<10))
	if err != nil {
		return "", err
	}
	if res.StatusCode != http.StatusOK {
		return "", errors.New(strings.TrimSpace(string(out)))
	}
	return string(out), nil
}
