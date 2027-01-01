package repository

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

type skillBlob struct{ path, object string }

// readerEnv keeps the clone's own settings from making Git run anything while serve, which
// holds the owner's list, reads it. Git must not fetch a missing object, and may use no
// transport at all: the empty list allows none, where any word would allow a helper so named.
var readerEnv = []string{"GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL="}

// CommittedSkills reads skills/ from the last commit, never from the folder: a file that is not
// committed cannot be approved. Nothing in a commit can lead out of it, as no link is followed.
// A skill with anything wrong is left out and logged for the owner.
func (r hivestashDBReaderImpl) CommittedSkills(ctx context.Context) ([]entity.Skill, error) {
	reader := hivestashDBWriterImpl{dir: r.dir, env: readerEnv} // it only reads here
	git := reader.run
	// The database must be the top of its repository, or another one's commits would be read.
	if prefix, err := git(ctx, "", "", "rev-parse", "--show-prefix"); err != nil || strings.TrimSpace(prefix) != "" {
		return nil, errors.Join(errors.New("the hivestash-db is not the top of a Git repository"), err)
	}
	head, err := reader.head(ctx)
	if head == "" || err != nil {
		return nil, err
	}
	out, err := git(ctx, "", "", "--no-replace-objects", "ls-tree", "-r", "-z", "-l", head, "--", "skills/")
	if err != nil {
		return nil, err
	}

	var names []string // in the order of the tree
	folders, sizes, broken := map[string][]skillBlob{}, map[string]int{}, map[string]string{}
	for _, entry := range strings.Split(out, "\x00") {
		info, path, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(info) // mode, type, object, size
		rest, inSkills := strings.CutPrefix(path, "skills/")
		name, file, inFolder := strings.Cut(rest, "/")
		if !ok || len(fields) != 4 || !inSkills {
			continue
		}
		mode := fields[0]
		if !inFolder {
			if mode != "100644" && mode != "100755" { // a link or submodule where a skill would be
				log.Printf("skill %q left out: not a folder", name)
			}
			continue
		}
		if _, seen := folders[name]; !seen {
			names = append(names, name)
			folders[name] = nil
		}
		size, err := strconv.Atoi(fields[3])
		switch {
		case mode != "100644" && mode != "100755":
			broken[name] = fmt.Sprintf("%q is a link or submodule", file)
		case err != nil:
			broken[name] = fmt.Sprintf("%q is missing from the repository", file)
		case size > vault.MaxSkillBytes-sizes[name]:
			broken[name] = "too large"
		case len(folders[name]) == vault.MaxSkillFiles:
			broken[name] = "too many files"
		default:
			sizes[name] += size
			folders[name] = append(folders[name], skillBlob{file, fields[2]})
		}
	}

	// Only what passed so far is read.
	var wanted strings.Builder
	for _, name := range names {
		if broken[name] == "" && vault.SkillName(name) {
			for _, b := range folders[name] {
				wanted.WriteString(b.object + "\n")
			}
		}
	}
	blobs := ""
	if wanted.Len() > 0 {
		if blobs, err = git(ctx, "", wanted.String(), "--no-replace-objects", "cat-file", "--batch"); err != nil {
			return nil, err
		}
	}

	var skills []entity.Skill
	for _, name := range names {
		var files []entity.SkillFile
		if broken[name] == "" && vault.SkillName(name) {
			for _, b := range folders[name] {
				var text string
				if text, blobs, err = nextBlob(blobs); err != nil {
					return nil, err
				}
				files = append(files, entity.SkillFile{Path: b.path, Text: text})
			}
		}
		s, err := vault.Skill(name, files)
		if why := broken[name]; why != "" {
			err = errors.New(why)
		}
		if err != nil {
			log.Printf("skill %q left out: %v", name, err)
			continue
		}
		skills = append(skills, s)
	}
	return skills, nil
}

// nextBlob takes the first object off the output of cat-file --batch.
func nextBlob(out string) (text, rest string, err error) {
	header, rest, _ := strings.Cut(out, "\n")
	fields := strings.Fields(header) // object, type, size
	if len(fields) == 3 {
		if n, err := strconv.Atoi(fields[2]); err == nil && n >= 0 && n < len(rest) {
			return rest[:n], rest[n+1:], nil
		}
	}
	return "", "", fmt.Errorf("git cat-file: unexpected answer %q", header)
}
