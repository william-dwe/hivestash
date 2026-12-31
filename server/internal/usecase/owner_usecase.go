// Package usecase holds the rules: who may do what, and how. It knows nothing of
// HTTP or MCP.
package usecase

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/william-dwe/hivestash/server/internal/errorlist"
)

const (
	maxFailures = 5
	lockout     = 15 * time.Minute
	iterations  = 600_000
)

// HashPassword returns the form the owner password is configured and kept in.
func HashPassword(password string) (string, error) {
	if len(password) < 12 {
		return "", errors.New("the owner password needs at least 12 characters")
	}
	salt := make([]byte, 16)
	rand.Read(salt) // never fails since Go 1.24
	key, err := pbkdf2.Key(sha256.New, password, salt, iterations, 32)
	b := base64.RawStdEncoding.EncodeToString
	return "pbkdf2-sha256:" + b(salt) + ":" + b(key), err
}

func parseHash(h string) (salt, key []byte, err error) {
	parts := strings.Split(h, ":")
	if len(parts) != 3 || parts[0] != "pbkdf2-sha256" {
		return nil, nil, errors.New("bad password hash; make one with: hivestash hash-password")
	}
	if salt, err = base64.RawStdEncoding.DecodeString(parts[1]); err != nil {
		return nil, nil, err
	}
	key, err = base64.RawStdEncoding.DecodeString(parts[2])
	return salt, key, err
}

// OwnerUsecase checks that someone is the owner.
type OwnerUsecase interface {
	// Check returns nil, ErrWrongPassword or ErrLocked.
	Check(password string) error
}

type ownerUsecaseImpl struct {
	salt, key []byte

	mu       sync.Mutex
	failures []time.Time
}

// NewOwnerUsecase takes the password or, if set, its hash. It locks for everyone
// after too many failures.
func NewOwnerUsecase(password, hash string) (OwnerUsecase, error) {
	var err error
	if hash == "" {
		if hash, err = HashPassword(password); err != nil {
			return nil, err
		}
	}
	salt, key, err := parseHash(hash)
	if err != nil {
		return nil, err
	}
	return &ownerUsecaseImpl{salt: salt, key: key}, nil
}

func (u *ownerUsecaseImpl) Check(password string) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.failures = slices.DeleteFunc(u.failures, func(t time.Time) bool { return time.Since(t) > lockout })
	if len(u.failures) >= maxFailures {
		return errorlist.ErrLocked
	}
	got, err := pbkdf2.Key(sha256.New, password, u.salt, iterations, 32)
	if err != nil || subtle.ConstantTimeCompare(got, u.key) != 1 {
		u.failures = append(u.failures, time.Now())
		return errorlist.ErrWrongPassword
	}
	return nil
}
