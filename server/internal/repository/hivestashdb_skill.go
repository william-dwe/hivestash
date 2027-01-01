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
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

// SkillFolder lists what is committed under skills/<name>/, whether or not it makes a skill,
// with the id Git gives the folder as it is; both are empty if there is nothing.
func (r hivestashDBReaderImpl) SkillFolder(ctx context.Context, name string) (string, []entity.CommittedFile, error) {
	reader := hivestashDBWriterImpl{dir: r.dir, env: readerEnv} // it only reads here
	head, err := reader.head(ctx)
	if head == "" || err != nil {
		return "", nil, err
	}
	entry, err := reader.run(ctx, "", "", "--no-replace-objects", "ls-tree", "-z", head, "--", "skills/"+name)
	fields := strings.Fields(entry) // mode, type, object, path
	if len(fields) < 4 || err != nil {
		return "", nil, err
	}
	out, err := reader.run(ctx, "", "", "--no-replace-objects", "ls-tree", "-r", "-z", "-l", head, "--", "skills/"+name+"/")
	if err != nil {
		return "", nil, err
	}
	var files []entity.CommittedFile
	left := vault.MaxSkillBytes // what is shown is bounded
	for _, line := range strings.FieldsFunc(out, func(c rune) bool { return c == 0 }) {
		info, p, _ := strings.Cut(line, "\t")
		meta := strings.Fields(info) // mode, type, object, size
		if len(meta) != 4 {
			continue
		}
		f := entity.CommittedFile{Path: strings.TrimPrefix(p, "skills/"+name+"/")}
		size, err := strconv.Atoi(meta[3])
		switch {
		case meta[0] != "100644" && meta[0] != "100755" || err != nil:
			f.Unshown = "A link, a submodule or a missing file, which cannot be shown here."
		case size > left:
			f.Unshown = fmt.Sprintf("%d bytes, too large to be shown here.", size)
		default:
			if f.Text, err = reader.run(ctx, "", "", "--no-replace-objects", "cat-file", "blob", meta[2]); err != nil {
				return "", nil, err
			}
			left -= size
			if !utf8.ValidString(f.Text) || strings.ContainsRune(f.Text, 0) {
				f.Text, f.Unshown = "", fmt.Sprintf("%d bytes that are not text, which cannot be shown here.", size)
			}
		}
		files = append(files, f)
	}
	return fields[2], files, nil
}

// kept refuses to write over or delete what is in the folder and in no commit: nothing could
// bring it back. A file may differ in its line ends, or already hold the new text.
func (r hivestashDBWriterImpl) kept(ctx context.Context, head string, f newFile) error {
	entry := ""
	if head != "" {
		var err error
		if entry, err = r.run(ctx, "", "", "--no-replace-objects", "ls-tree", "-z", head, "--", f.path); err != nil {
			return err
		}
	}
	committed := "" // the id of the committed file
	if fields := strings.Fields(entry); len(fields) > 2 {
		committed = fields[2]
	}
	uncommitted := fmt.Errorf("%w: %s", errorlist.ErrUncommitted, f.path)
	staged, err := r.run(ctx, "", "", "ls-files", "-s", "-z", "--", ":(literal)"+f.path)
	if err != nil {
		return err
	}
	if fields := strings.Fields(staged); len(fields) > 2 && fields[1] != committed {
		return uncommitted
	}
	now, err := os.ReadFile(filepath.Join(r.dir, f.path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil // nothing there to lose
	}
	if err != nil || !f.gone && string(now) == f.text {
		return err
	}
	if committed != "" {
		was, err := r.run(ctx, "", "", "--no-replace-objects", "cat-file", "blob", committed)
		if err != nil || was == string(now) || was == strings.ReplaceAll(string(now), "\r\n", "\n") {
			return err
		}
	}
	return uncommitted
}

func (r hivestashDBWriterImpl) SkillFolder(ctx context.Context, name string) (string, []entity.CommittedFile, error) {
	return hivestashDBReaderImpl{r.dir}.SkillFolder(ctx, name)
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
		if err := r.kept(ctx, head, f); err != nil {
			return err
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
