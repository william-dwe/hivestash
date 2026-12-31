package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
)

// CommitterRepository hands notes to the committer over its Unix socket.
type CommitterRepository interface {
	Save(ctx context.Context, sub entity.Submission) (string, error)
}

type committerRepositoryImpl struct{ socket string }

// NewCommitterRepository talks to the committer listening on socket.
func NewCommitterRepository(socket string) CommitterRepository {
	return committerRepositoryImpl{socket}
}

func (r committerRepositoryImpl) Save(ctx context.Context, sub entity.Submission) (string, error) {
	body, err := json.Marshal(sub)
	if err != nil {
		return "", err
	}
	h := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", r.socket)
		}}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://committer/capture", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	res, err := h.Do(req)
	if err != nil {
		return "", errorlist.ErrNoCommitter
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
