package repository

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
)

func (r hivestashDBWriterImpl) SkillVersion(ctx context.Context, name string) (string, error) {
	skills, err := hivestashDBReaderImpl{r.dir}.CommittedSkills(ctx)
	for _, s := range skills {
		if s.Name == name {
			return s.Version, err
		}
	}
	return "", err
}

// WriteSkill expects a name and paths that vault.ProposedSkill accepted. Others can write in
// the clone, so no link in it is followed, and the bytes are stored as given.
func (r hivestashDBWriterImpl) WriteSkill(ctx context.Context, name string, files []entity.SkillFile, message string) error {
	folder := "skills/" + name
	head, err := r.head(ctx)
	if err != nil {
		return err
	}
	var old []string
	if head != "" {
		out, err := r.run(ctx, "", "", "--no-replace-objects", "ls-tree", "-r", "-z", "--name-only", head, "--", folder+"/")
		if err != nil {
			return err
		}
		old = strings.FieldsFunc(out, func(c rune) bool { return c == 0 })
	}
	var changes []newFile
	var kept []string
	add := func(f newFile) error {
		if err := r.noLink(f.path); err != nil {
			return fmt.Errorf("%w: %s", errorlist.ErrRefused, err)
		}
		f.base, err = r.version(f.path)
		changes = append(changes, f)
		return err
	}
	for _, f := range files {
		p := path.Join(folder, f.Path)
		kept = append(kept, p)
		for _, o := range old {
			if strings.HasPrefix(o, p+"/") || strings.HasPrefix(p, o+"/") {
				return fmt.Errorf("%w: a file became a folder, or the other way round; remove the skill first", errorlist.ErrRefused)
			}
		}
		if err := add(newFile{path: p, text: f.Text, exact: true}); err != nil {
			return err
		}
	}
	for _, p := range old {
		if !slices.Contains(kept, p) {
			if err := add(newFile{path: p, exact: true, gone: true}); err != nil {
				return err
			}
		}
	}
	if len(changes) == 0 {
		return nil
	}
	return r.commit(ctx, message, changes...)
}

// noLink refuses a path of the database that leads through a link, or ends at one or at a folder.
func (r hivestashDBWriterImpl) noLink(rel string) error {
	at := r.dir
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		at = filepath.Join(at, part)
		info, err := os.Lstat(at)
		switch last := i == len(parts)-1; {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return err
		case last && !info.Mode().IsRegular() || !last && !info.IsDir():
			return errors.New(strings.Join(parts[:i+1], "/") + " is a link, or a file where a folder belongs")
		}
	}
	return nil
}
