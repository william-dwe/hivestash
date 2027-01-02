package vault

import (
	"strings"
	"testing"
)

func TestSetAsset(t *testing.T) {
	const rest = "title: A page\nsources: [aa]\nverification_status: verified\nverified_at: 2026-01-31\nverified_by: me\n"
	for name, c := range map[string]struct{ before, after string }{
		"missing":     {rest, rest + "asset: client_1\n"},
		"empty":       {"asset:\n" + rest, "asset: client_1\n" + rest},
		"unknown":     {rest + "asset: \"client_9\" \n", rest + "asset: client_1\n"},
		"inline list": {"asset: [client_1, client_2]\n" + rest, "asset: client_1\n" + rest},
		"block list":  {"asset:\n  - client_1\n  - client_2\n" + rest, "asset: client_1\n" + rest},
	} {
		const body = "asset: stays in the text\n---\nasset: and here\n"
		got, err := SetAsset("---\n"+c.before+"---\n"+body, "client_1")
		if err != nil || got != "---\n"+c.after+"---\n"+body {
			t.Errorf("%s: %v\n%s", name, err, got)
		}
	}
	if got, err := SetAsset("---\r\ntitle: A\r\n---\r\nbody\r\n", "general"); err != nil || got != "---\ntitle: A\nasset: general\n---\nbody\n" {
		t.Errorf("line ends: %v %q", err, got)
	}
	if _, err := SetAsset("no settings", "general"); err == nil {
		t.Error("changed a page that cannot be read")
	}
}

func TestSetMetaKeepsTheRest(t *testing.T) {
	got, err := setSidecar(`{"source":"a <b> & c","n":12345678901234567890,"asset":"x"}`, "client_1")
	if err != nil || strings.TrimSpace(got) != `{"asset":"client_1","n":12345678901234567890,"source":"a <b> & c"}` {
		t.Error(err, got)
	}
	if got, err = setSidecar("", "general"); err != nil || strings.TrimSpace(got) != `{"asset":"general"}` {
		t.Error("no sidecar yet:", err, got)
	}
	got, err = setCaptures(`{"captures":[{"source":"a","asset":"client_2"},{"source":"b","extra":[1]}],"note":"kept"}`, "client_1")
	if err != nil || strings.Count(got, `"asset": "client_1"`) != 2 || !strings.Contains(got, `"extra"`) || !strings.Contains(got, `"note": "kept"`) {
		t.Error(err, got)
	}
}
