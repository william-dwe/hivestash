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

// keyScopes turns the owner's choice into scopes, as approving a sign-in does.
func keyScopes(permission string, sensitive bool) ([]string, error) {
	scopes, ok := NewAccessUsecase(nil, false).Grant(permission, sensitive, false)
	if !ok {
		return nil, errorlist.ErrBadKey
	}
	return scopes, nil
}

// CreateKey makes a key for one agent. The owner can read it again in the list of agents.
func (u *adminPanelUsecaseImpl) CreateKey(name, permission string, sensitive bool) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 60 || strings.ContainsFunc(name, unicode.IsControl) {
		return "", errorlist.ErrBadKey
	}
	scopes, err := keyScopes(permission, sensitive)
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
	err = u.agents.AddKey(entity.Agent{ClientID: "key-" + strings.ToLower(rand.Text()[:10]), Name: name, Since: time.Now(),
		Scopes: scopes, Token: key}, hashKey(key))
	if err != nil {
		return "", errorlist.ErrAgents
	}
	return key, nil
}

// SetPermission changes what a key may do, from its next request on.
func (u *adminPanelUsecaseImpl) SetPermission(id, permission string, sensitive bool) error {
	scopes, err := keyScopes(permission, sensitive)
	if err != nil {
		return err
	}
	if u.agents.SetKeyScopes(id, scopes) != nil {
		return errorlist.ErrBadKey
	}
	return nil
}
