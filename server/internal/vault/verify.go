package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

// Version identifies the exact text of a page, as the owner read it.
func Version(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// SetVerification returns the page with only its three verification fields changed.
func SetVerification(text string, verified bool, date string) (string, error) {
	if _, _, err := parsePage(text); err != nil {
		return "", err
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	fields := []string{"verification_status: unverified"}
	if verified {
		fields = []string{"verification_status: verified", "verified_at: " + date, "verified_by: me"}
	}
	var out []string
	placed, inHead := false, true
	for i, line := range lines {
		if inHead && i > 0 && line == "---" {
			if !placed {
				out = append(out, fields...)
			}
			inHead = false
		}
		if inHead && (strings.HasPrefix(line, "verified_at:") || strings.HasPrefix(line, "verified_by:")) {
			continue
		}
		if inHead && strings.HasPrefix(line, "verification_status:") {
			out, placed = append(out, fields...), true
			continue
		}
		out = append(out, line)
	}
	result := strings.Join(out, "\n")
	if _, _, err := parsePage(result); err != nil {
		return "", errors.New("the changed page cannot be read")
	}
	return result, nil
}
