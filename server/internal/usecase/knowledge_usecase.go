package usecase

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/repository"
)

var linkRe = regexp.MustCompile(`\[\[([^\]|#]+)([^\]]*)\]\]`)

// KnowledgeUsecase is what an agent may learn from the knowledge base.
type KnowledgeUsecase interface {
	Rules(agent entity.Agent) (string, error)
	Search(ctx context.Context, agent entity.Agent, query string, f entity.Filter) ([]entity.Hit, error)
	// Read finds a page by id, path or title, optionally one section of it.
	Read(agent entity.Agent, page, section string) (entity.Page, error)
	// Skills lists the approved skills.
	Skills(ctx context.Context, agent entity.Agent) ([]entity.Skill, error)
	// Skill returns one approved skill by name.
	Skill(ctx context.Context, agent entity.Agent, name string) (entity.Skill, error)
}

type knowledgeUsecaseImpl struct {
	knowledge repository.HivestashDBReader
	search    repository.SearchIndexRepository
	rules     string
	earlier   []string
	approvals repository.SkillApprovalRepository
}

// KnowledgeUsecaseConfig wires a KnowledgeUsecase.
type KnowledgeUsecaseConfig struct {
	HivestashDBReader     repository.HivestashDBReader
	SearchIndexRepository repository.SearchIndexRepository
	Rules                 string // the generic rules every hivestash-db starts with
	// EarlierRules are the hashes of the rules earlier versions started a database with.
	EarlierRules []string
	// SkillApprovals is the owner's list. Nil serves no skill.
	SkillApprovals repository.SkillApprovalRepository
}

// NewKnowledgeUsecase returns the usecase.
func NewKnowledgeUsecase(c KnowledgeUsecaseConfig) KnowledgeUsecase {
	return &knowledgeUsecaseImpl{c.HivestashDBReader, c.SearchIndexRepository, c.Rules, c.EarlierRules, c.SkillApprovals}
}

// visible returns the docs this agent may know about, with links to hidden ones removed.
func (u *knowledgeUsecaseImpl) visible(agent entity.Agent) ([]entity.Document, error) {
	all, err := u.knowledge.Docs()
	if err != nil {
		return nil, errorlist.ErrKnowledgeBase
	}
	known := u.knowledge.Assets()
	n := names{hidden: map[string]bool{}, open: map[string]bool{}}
	var out []entity.Document
	for _, d := range all {
		into := n.hidden
		if maySee(agent, known, item{asset: d.Asset, sensitive: d.Sensitive}) {
			out = append(out, d)
			into = n.open
		} else {
			n.unsure = n.unsure || d.NamesUnclear
		}
		stem := strings.TrimSuffix(filepath.Base(d.Path), ".md")
		for _, name := range append([]string{d.ID, d.Title, stem}, d.Aliases...) {
			if name != "" {
				into[strings.ToLower(name)] = true
			}
		}
	}
	for i := range out {
		out[i].Text = redact(out[i], n)
	}
	return out, nil
}

// names are what the pages and notes are known by, in lower case.
type names struct {
	hidden, open map[string]bool
	unsure       bool // some hidden page may have names that are not known
}

// hides reports whether a link to name must not be shown. A name that an open page has says
// nothing of a hidden page with the same one. A note's text comes from an agent, which could
// otherwise write a name and read back whether a hidden page has it, so there every name
// without an open page is hidden.
func (n names) hides(name string, inbox bool) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return !n.open[name] && (inbox || n.unsure || n.hidden[name])
}

// hidesTarget is hides for a relation, which may hold more than a name, such as "Name#Part".
func (n names) hidesTarget(target string) bool {
	target = strings.ToLower(strings.TrimSpace(target))
	if n.open[target] {
		return false
	}
	if n.unsure {
		return true
	}
	for name := range n.hidden {
		if strings.Contains(target, name) {
			return true
		}
	}
	return false
}

func redact(d entity.Document, n names) string {
	text := d.Text
	if !d.Inbox {
		text = strings.ReplaceAll(text, "\r\n", "\n") // as pages are parsed
	}
	text = linkRe.ReplaceAllStringFunc(text, func(l string) string {
		if n.hides(linkRe.FindStringSubmatch(l)[1], d.Inbox) {
			return "[[hidden]]"
		}
		return l
	})
	// Frontmatter relations name pages without brackets.
	head, body, ok := strings.Cut(text, "\n---\n")
	if !ok || d.Inbox {
		return text
	}
	before, relations, found := strings.Cut(head, "\nrelations:")
	targets := slices.DeleteFunc(slices.Clone(d.Relations), func(t string) bool { return t == "" })
	if found && len(targets) > 0 {
		// Longest first, so that a name inside another one does not split it.
		slices.SortFunc(targets, func(a, b string) int { return len(b) - len(a) })
		for i, t := range targets {
			targets[i] = regexp.QuoteMeta(t)
		}
		relations = regexp.MustCompile(strings.Join(targets, "|")).ReplaceAllStringFunc(relations, func(t string) string {
			if n.hidesTarget(t) {
				return "hidden"
			}
			return t
		})
		head = before + "\nrelations:" + relations
	}
	return head + "\n---\n" + body
}

func (u *knowledgeUsecaseImpl) Rules(agent entity.Agent) (string, error) {
	if !agent.CanRead() {
		return "", errorlist.ErrCannotRead
	}
	own, err := u.knowledge.OwnRules()
	if err != nil {
		return "", errorlist.ErrKnowledgeBase
	}
	rules := u.rules
	// An untouched copy of earlier rules adds nothing.
	sum := sha256.Sum256([]byte(strings.ReplaceAll(own, "\r\n", "\n")))
	if own != "" && own != u.rules && !slices.Contains(u.earlier, hex.EncodeToString(sum[:])) {
		rules += "\n# The owner's additions and overrides\n\n" + own
	}
	held := strings.Join(heldAssets(agent, u.knowledge.Assets()), ", ")
	return strings.TrimRight(rules, "\n") + "\n\n# This connection\n\nAssets this connection holds: " + cmp.Or(held, "none") + "\n", nil
}

func (u *knowledgeUsecaseImpl) Search(ctx context.Context, agent entity.Agent, query string, f entity.Filter) ([]entity.Hit, error) {
	if !agent.CanRead() {
		return nil, errorlist.ErrCannotRead
	}
	if len(strings.Fields(query)) == 0 {
		return nil, errorlist.ErrEmptyQuery
	}
	docs, err := u.visible(agent)
	if err != nil {
		return nil, err
	}
	docs = slices.DeleteFunc(docs, func(d entity.Document) bool { return !f.Matches(d) })
	return u.search.Search(ctx, docs, query)
}

func (u *knowledgeUsecaseImpl) Read(agent entity.Agent, page, name string) (entity.Page, error) {
	if !agent.CanRead() {
		return entity.Page{}, errorlist.ErrCannotRead
	}
	docs, err := u.visible(agent)
	if err != nil {
		return entity.Page{}, err
	}
	i := slices.IndexFunc(docs, func(d entity.Document) bool {
		return page != "" && (d.ID == page || d.Path == page || strings.EqualFold(d.Title, page))
	})
	if i < 0 {
		return entity.Page{}, errorlist.ErrNoSuchPage
	}
	d := docs[i]
	version := sha256.Sum256([]byte(d.Text))
	text := d.Text
	if name != "" {
		if text = section(text, name); text == "" {
			return entity.Page{}, errorlist.ErrNoSuchSection
		}
	}
	return entity.Page{Path: d.Path, Version: hex.EncodeToString(version[:8]), Text: text, Inbox: d.Inbox}, nil
}

// section returns a heading and everything under it.
func section(text, name string) string {
	var out []string
	level := 0
	for _, line := range strings.Split(text, "\n") {
		n := len(line) - len(strings.TrimLeft(line, "#"))
		if n > 0 && strings.HasPrefix(line[n:], " ") {
			if level > 0 && n <= level {
				break
			}
			if level == 0 && strings.EqualFold(strings.TrimSpace(line[n:]), name) {
				level = n
			}
		}
		if level > 0 {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}
