package vault

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/william-dwe/hivestash/server/internal/entity"
)

const maxShown = 1 << 20

// Raw returns the items in raw/. An item's id is the 16 characters citations use, and one
// that is not text has none to show. A link leading out of dir is not followed.
func Raw(dir string) ([]entity.Document, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), "raw")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var docs []entity.Document
	for _, e := range entries {
		m := rawNameRe.FindStringSubmatch(e.Name())
		if m == nil || strings.HasSuffix(e.Name(), metaSuffix) || !e.Type().IsRegular() {
			continue
		}
		b, err := readShown(root, path.Join("raw", e.Name()))
		if err != nil {
			continue
		}
		d := entity.Document{Path: path.Join("raw", e.Name()), ID: m[1][:16], Title: e.Name(), Sensitive: true}
		var meta Meta
		if side, err := readShown(root, path.Join("raw", m[1]+metaSuffix)); err == nil && json.Unmarshal(side, &meta) == nil && len(meta.Captures) > 0 {
			c := meta.Captures[0]
			d.Asset = meta.Asset()
			d.Sensitive, d.Source, d.Author, d.Date = meta.Sensitive(), c.Source, c.Author, c.Date
		}
		if utf8.Valid(b) {
			d.Text = string(b)
		}
		docs = append(docs, d)
	}
	return docs, nil
}

func readShown(root *os.Root, name string) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxShown))
}
