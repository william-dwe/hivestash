// Package oauth serves sign-in: registration, consent, tokens and discovery.
package oauth

import (
	"encoding/json"
	"log"
	"net/http"

	"authelia.com/provider/oauth2"
)

// ClientNames says what a registered client calls itself.
type ClientNames interface{ ClientName(id string) string }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// logError records why a client failed. It holds no tokens or passwords.
func logError(where string, err error) {
	e := oauth2.ErrorToRFC6749Error(err)
	log.Printf("%s error: %s: %s %s", where, e.ErrorField, e.HintField, e.DebugField)
}
