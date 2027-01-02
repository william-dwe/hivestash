package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/william-dwe/hivestash/server/internal/entity"
)

// ErrStale says that an item is not, or no longer, there in the version given.
var ErrStale = errors.New("the item changed since it was shown")

// Edit is a new text for a file that must still have the version Base, or not exist if that is "".
type Edit struct{ Path, Base, Text string }

// sortable is one item and what it takes to give it an asset.
type sortable struct {
	entity.AssetHolder
	title  string
	file   string // what an asset is written into
	text   string // that file, "" if there is none
	fields map[string]field
	body   string
}

// AssetHolders returns the pages, notes and originals.
func AssetHolders(dir string) ([]entity.AssetHolder, error) {
	found, err := sortables(dir, Assets(dir))
	out := make([]entity.AssetHolder, len(found))
	for i, s := range found {
		out[i] = s.AssetHolder
	}
	return out, err
}

func sortables(dir string, known []string) ([]sortable, error) {
	docs, err := Docs(dir)
	if err != nil {
		return nil, err
	}
	originals, err := Raw(dir)
	if err != nil {
		return nil, err
	}
	var out []sortable
	for _, d := range append(docs, originals...) {
		s := sortable{title: d.Title}
		s.Document, s.Path = d, d.Path
		switch {
		case d.Inbox:
			s.Kind, s.file = entity.KindNote, d.Path+metaSuffix
			err = s.readMeta(dir, func(b []byte) error {
				var c Capture
				if err := json.Unmarshal(b, &c); err != nil {
					return err
				}
				s.Reason = whyNot(known, c.Asset)
				return nil
			})
		case strings.HasPrefix(d.Path, "raw/"):
			id := strings.TrimSuffix(path.Base(d.Path), path.Ext(d.Path))
			s.Kind, s.file = entity.KindRaw, "raw/"+id+metaSuffix
			err = s.readMeta(dir, func(b []byte) error {
				var m Meta
				if err := json.Unmarshal(b, &m); err != nil || len(m.Captures) == 0 {
					return errors.Join(err, errors.New("no captures"))
				}
				s.Reason = disputed(known, m)
				return nil
			})
			if s.text == "" {
				s.Blocked = true
			}
		case !strings.HasSuffix(d.Path, ".md"):
			continue // not a page
		default:
			s.Kind, s.file, s.text = entity.KindWiki, d.Path, d.Text
			if s.fields, s.body, err = parsePage(d.Text); err != nil {
				s.Blocked, s.Reason, err = true, "The page cannot be read. Repair its settings in the file first", nil
			} else if s.Reason = whyNot(known, s.fields["asset"].scalar); s.fields["asset"].kind == 'l' || s.fields["asset"].kind == 'm' {
				s.Reason = "Its asset is not one name"
			} else if a := s.fields["asset"].scalar; a != "" && s.Reason == "" {
				s.Reason = fmt.Sprintf("Says %s, but cites a source that is not in %s", a, orGeneral(a))
			}
		}
		if err != nil {
			return nil, err
		}
		if slices.Contains(known, d.Asset) && !s.Blocked {
			s.Reason = ""
		}
		if s.Blocked && s.Reason == "" {
			s.Reason = "Its " + metaSuffix + " file cannot be read. Repair it first"
		}
		s.Version = Version(d.Text + "\x00" + s.text)
		out = append(out, s)
	}
	return out, nil
}

// readMeta reads the file beside an item. One that is not understood blocks the item.
func (s *sortable) readMeta(dir string, understand func([]byte) error) error {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(s.file)))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	s.text = string(b)
	s.Blocked = understand(b) != nil
	return nil
}

func whyNot(known []string, asset string) string {
	if asset == "" || slices.Contains(known, asset) {
		return ""
	}
	return asset + " is not in the config"
}

// disputed says what keeps an original's captures from having one asset.
func disputed(known []string, m Meta) string {
	if a := m.Asset(); a != "" {
		return whyNot(known, a)
	}
	var names []string
	for _, c := range m.Captures {
		name := c.Asset
		if name == "" {
			name = "none"
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if len(names) < 2 {
		return ""
	}
	return "Captured under different assets: " + strings.Join(names, ", ")
}

func orGeneral(asset string) string {
	if asset == entity.AssetGeneral {
		return asset
	}
	return asset + " or " + entity.AssetGeneral
}

// Assign works out the edits that give all the items the asset. It returns ErrStale if one is not
// as shown, and otherwise an error for the owner to read if one cannot have that asset: a page may
// cite only its own asset and general, and no page may be left citing what is no longer its own.
func Assign(dir string, change entity.AssetChange) ([]Edit, error) {
	known := Assets(dir)
	if !slices.Contains(known, change.Asset) {
		return nil, errors.New("the asset is not in the config")
	}
	raw, err := rawMetas(dir)
	if err != nil {
		return nil, err
	}
	found, err := sortables(dir, known)
	if err != nil {
		return nil, err
	}
	var items []sortable
	for _, item := range change.Items {
		i := slices.IndexFunc(found, func(s sortable) bool { return s.AssetItem == item })
		if i < 0 {
			return nil, ErrStale
		}
		if found[i].Blocked {
			return nil, fmt.Errorf("%q: %s", found[i].title, lower(found[i].Reason))
		}
		if !slices.ContainsFunc(items, func(s sortable) bool { return s.AssetItem == item }) {
			items = append(items, found[i])
		}
	}

	after := maps.Clone(raw) // the originals as they will be
	var edits []Edit
	for _, s := range items {
		e := Edit{Path: s.file, Base: Version(s.text)}
		if s.text == "" {
			e.Base = ""
		}
		switch s.Kind {
		case entity.KindNote:
			e.Text, err = setSidecar(s.text, change.Asset)
		case entity.KindRaw:
			var m Meta
			if e.Text, err = setCaptures(s.text, change.Asset); err == nil {
				err = json.Unmarshal([]byte(e.Text), &m)
			}
			after[strings.TrimSuffix(path.Base(s.file), metaSuffix)] = m
		default:
			e.Text, err = SetAsset(s.text, change.Asset)
		}
		if err != nil {
			return nil, fmt.Errorf("%q: %w", s.title, err)
		}
		edits = append(edits, e)
	}
	for _, s := range items {
		if s.Kind == entity.KindWiki {
			if why := badSource(s.fields, s.body, change.Asset, after); why != "" {
				return nil, fmt.Errorf("%q %s", s.title, why)
			}
		}
	}
	if err := leavesPagesWhole(dir, known, raw, after, items); err != nil {
		return nil, err
	}
	return edits, nil
}

// badSource says which source keeps a page out of an asset, or "".
func badSource(f map[string]field, body, asset string, raw map[string]Meta) string {
	for _, ref := range cited(f, body) {
		ids := matches(raw, ref)
		if len(ids) == 0 {
			return fmt.Sprintf("cites source %s, which is not in raw/. Repair the page first", ref)
		}
		for _, id := range ids {
			switch from := raw[id].Asset(); from {
			case asset, entity.AssetGeneral:
			case "":
				return fmt.Sprintf("cites source %s, which has no asset yet. Assign the source first, or both together on the Review page", id[:16])
			default:
				return fmt.Sprintf("cites source %s of %s, so it cannot belong to %s", id[:16], from, asset)
			}
		}
	}
	return ""
}

// leavesPagesWhole refuses to give an original an asset that a page which cites it, and is not
// being changed too, cannot cite. Such a page would be an error that stops indexing.
func leavesPagesWhole(dir string, known []string, before, after map[string]Meta, items []sortable) error {
	changed := map[string]bool{}
	for id := range after {
		if before[id].Asset() != after[id].Asset() {
			changed[id] = true
		}
	}
	if len(changed) == 0 {
		return nil
	}
	docs, err := Docs(dir)
	if err != nil {
		return err
	}
	for _, d := range docs {
		if d.Inbox || slices.ContainsFunc(items, func(s sortable) bool { return s.Path == d.Path }) {
			continue
		}
		f, body, err := parsePage(d.Text)
		says := f["asset"].scalar
		if err != nil || !slices.Contains(known, says) {
			continue
		}
		for _, ref := range cited(f, body) {
			for _, id := range matches(after, ref) {
				now := after[id].Asset()
				if !changed[id] || now == says || now == entity.AssetGeneral {
					continue
				}
				if before[id].Asset() != "" {
					return fmt.Errorf("%q says %s and cites it, so it can only belong to %s", d.Title, says, orGeneral(says))
				}
				return fmt.Errorf("%q says %s and cites source %s, which cannot then belong to %s. Select the page too, or choose %s",
					d.Title, says, id[:16], now, says)
			}
		}
	}
	return nil
}

func lower(s string) string { return strings.ToLower(s[:1]) + s[1:] }

// setSidecar gives a note's details the asset and keeps everything else in them.
func setSidecar(text, asset string) (string, error) {
	fields := map[string]any{}
	if text != "" {
		if err := decode(text, &fields); err != nil {
			return "", err
		}
	}
	fields["asset"] = asset
	return encode(fields, "")
}

// setCaptures gives every capture of an original the asset and keeps everything else.
func setCaptures(text, asset string) (string, error) {
	var meta map[string]any
	if err := decode(text, &meta); err != nil {
		return "", err
	}
	captures, _ := meta["captures"].([]any)
	for _, c := range captures {
		fields, ok := c.(map[string]any)
		if !ok {
			return "", errors.New("a capture is not understood")
		}
		fields["asset"] = asset
	}
	return encode(meta, "  ")
}

func decode(text string, v any) error {
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber() // keeps a number as it was written
	return d.Decode(v)
}

func encode(v any, indent string) (string, error) {
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	e.SetIndent("", indent)
	err := e.Encode(v)
	return out.String(), err
}

// SetAsset returns the page with only its asset changed.
func SetAsset(text, asset string) (string, error) {
	before, body, err := parsePage(text)
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var out []string
	placed, inHead, inAsset := false, true, false
	for i, line := range lines {
		if inHead && i > 0 && line == "---" {
			if !placed {
				out = append(out, "asset: "+asset)
			}
			inHead = false
		}
		if inHead && inAsset && (strings.HasPrefix(line, " ") || strings.TrimSpace(line) == "") {
			continue // the rest of a list
		}
		inAsset = inHead && isField(line, "asset")
		if inAsset {
			out, placed = append(out, "asset: "+asset), true
			continue
		}
		out = append(out, line)
	}
	result := strings.Join(out, "\n")
	after, same, err := parsePage(result)
	if err != nil || same != body || after["asset"].scalar != asset {
		return "", errors.New("the changed page cannot be read")
	}
	delete(before, "asset")
	delete(after, "asset")
	if !maps.EqualFunc(before, after, func(a, b field) bool {
		return a.kind == b.kind && a.scalar == b.scalar && slices.Equal(a.list, b.list) && maps.EqualFunc(a.m, b.m, slices.Equal)
	}) {
		return "", errors.New("the page would change in other ways too")
	}
	return result, nil
}

func isField(line, name string) bool {
	k, _, ok := strings.Cut(line, ":")
	return ok && strings.TrimSpace(k) == name && !strings.HasPrefix(line, " ")
}
