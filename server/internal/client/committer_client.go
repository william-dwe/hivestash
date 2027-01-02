// Package client calls other programs: the committer and the alert address.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
)

// CommitterClient hands notes to the committer over its Unix socket.
type CommitterClient interface {
	Save(ctx context.Context, sub entity.Submission) (string, error)
	Verify(ctx context.Context, path, version string, verified bool) error
	Skill(ctx context.Context, c entity.SkillChange) error
	// Assign returns ErrRefused with the reason if the items cannot have that asset.
	Assign(ctx context.Context, change entity.AssetChange) error
}

type committerClientImpl struct{ socket string }

// NewCommitterClient talks to the committer listening on socket.
func NewCommitterClient(socket string) CommitterClient {
	return committerClientImpl{socket}
}

func (r committerClientImpl) Save(ctx context.Context, sub entity.Submission) (string, error) {
	return r.post(ctx, "/capture", sub)
}

func (r committerClientImpl) Verify(ctx context.Context, path, version string, verified bool) error {
	_, err := r.post(ctx, "/verify", entity.Verdict{Path: path, Version: version, Verified: verified})
	return err
}

func (r committerClientImpl) Skill(ctx context.Context, c entity.SkillChange) error {
	_, err := r.post(ctx, "/skill", c)
	return err
}

func (r committerClientImpl) Assign(ctx context.Context, change entity.AssetChange) error {
	_, err := r.post(ctx, "/assign", change)
	return err
}

func (r committerClientImpl) post(ctx context.Context, route string, in any) (string, error) {
	body, err := json.Marshal(in)
	if err != nil {
		return "", err
	}
	h := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", r.socket)
		}}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://committer"+route, bytes.NewReader(body))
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
	if res.StatusCode == http.StatusLocked {
		return "", errorlist.ErrUncommitted
	}
	if res.StatusCode == http.StatusConflict {
		return "", errorlist.ErrChanged
	}
	if res.StatusCode >= http.StatusInternalServerError {
		return "", errorlist.ErrCommitFailed
	}
	if why, ok := strings.CutPrefix(strings.TrimSpace(string(out)), errorlist.ErrRefused.Error()+": "); ok && res.StatusCode == http.StatusUnprocessableEntity {
		return "", fmt.Errorf("%w: %s", errorlist.ErrRefused, why)
	}
	if res.StatusCode != http.StatusOK {
		return "", errors.New(strings.TrimSpace(string(out)))
	}
	return string(out), nil
}
