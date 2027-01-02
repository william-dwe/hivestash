package usecase

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
)

// KeyPrefix starts every key, so it can be told apart from a sign-in token and
// recognised by the secret scan.
const KeyPrefix = "hsk_"

const maxKeys = 100

func hashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// KeyInput is what the owner chooses for a key. Permission is the older way to say Roles; give
// one of the two. Nil Assets means none for a new key and no change for one there is.
type KeyInput struct {
	Name, Permission string
	Roles, Assets    []string
	Sensitive        bool
}

// access turns the owner's choice into what a key holds.
func (in KeyInput) access(known []string) (entity.Agent, error) {
	permission := in.Permission
	if in.Roles != nil {
		if permission != "" {
			return entity.Agent{}, errorlist.ErrBadKey
		}
		permission = entity.ScopeOf(in.Roles)
	}
	scopes, ok := NewAccessUsecase(nil, false, nil).Grant(permission, in.Sensitive, false)
	if !ok {
		return entity.Agent{}, errorlist.ErrBadKey
	}
	a := entity.Agent{Scopes: scopes, Roles: entity.RolesOf(scopes)}
	if in.Assets != nil {
		if a.Assets, ok = pickAssets(known, in.Assets); !ok {
			return entity.Agent{}, errorlist.ErrBadAsset
		}
	}
	return a, nil
}

// CreateKey makes a key for one agent. The owner can read it again in the list of agents.
func (u *adminPanelUsecaseImpl) CreateKey(in KeyInput) (string, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 60 || strings.ContainsFunc(name, unicode.IsControl) {
		return "", errorlist.ErrBadKey
	}
	a, err := in.access(u.knowledge.Assets())
	if err != nil {
		return "", err
	}
	list, err := u.Agents()
	if err != nil {
		return "", err
	}
	if len(slices.DeleteFunc(list, func(a entity.Agent) bool { return !a.Key })) >= maxKeys {
		return "", errorlist.ErrBadKey
	}
	key := KeyPrefix + rand.Text() + rand.Text()
	a.ClientID, a.Name, a.Since, a.Token = "key-"+strings.ToLower(rand.Text()[:10]), name, time.Now(), key
	if u.agents.AddKey(a, hashKey(key)) != nil {
		return "", errorlist.ErrAgents
	}
	return key, nil
}

// SetAccess changes what a key holds, from its next request on.
func (u *adminPanelUsecaseImpl) SetAccess(id string, in KeyInput) error {
	a, err := in.access(u.knowledge.Assets())
	if err != nil {
		return err
	}
	a.ClientID = id
	if u.agents.SetKeyAccess(a) != nil {
		return errorlist.ErrBadKey
	}
	return nil
}
