package vault

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"

	"github.com/william-dwe/hivestash/server/internal/entity"
)

// Skills returns each skills/<name>/SKILL.md in dir. A link leading out of dir is not followed.
func Skills(dir string) ([]entity.Document, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), "skills")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var skills []entity.Document
	for _, e := range entries {
		rel := path.Join("skills", e.Name(), "SKILL.md")
		f, err := root.Open(rel)
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(f, 1<<20))
		f.Close()
		if err != nil {
			continue
		}
		skills = append(skills, entity.Document{Path: rel, ID: "skill-" + e.Name(), Title: e.Name(), Type: "skill", Text: string(b)})
	}
	return skills, nil
}
