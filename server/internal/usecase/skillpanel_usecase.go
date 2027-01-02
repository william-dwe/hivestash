package usecase

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/william-dwe/hivestash/server/internal/client"
	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

// committedID starts the id of a skill that is committed but not approved.
const committedID = "c-"

// WaitingSkill is something the owner has not decided on. Kind is "new", "update" or, for a
// commit nobody approved, "unapproved".
type WaitingSkill struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Kind        string     `json:"kind"`
	From        string     `json:"from,omitempty"`
	Proposed    *time.Time `json:"proposed,omitempty"`
}

// ListedSkill is a skill agents can load.
type ListedSkill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Date        string `json:"date,omitempty"` // when it was approved
	Sensitive   bool   `json:"sensitive"`
	Asset       string `json:"asset,omitempty"`
}

// SkillList is the owner's Skills page.
type SkillList struct {
	Waiting []WaitingSkill `json:"waiting"`
	Skills  []ListedSkill  `json:"skills"`
}

// ReviewFile is one file under review. Status is "same", "new", "changed" or "deleted", and
// "will be deleted" or "will be replaced" for a committed file nobody approved. Unshown says why
// such a file's lines are not given.
type ReviewFile struct {
	Path    string     `json:"path"`
	Status  string     `json:"status"`
	Lines   []DiffLine `json:"lines"`
	Unshown string     `json:"note,omitempty"`
}

// SkillReview is everything the owner is shown before deciding. Every text has its hidden
// characters written out. Token stands for exactly what is shown.
type SkillReview struct {
	WaitingSkill
	Source    string       `json:"source,omitempty"`
	Works     string       `json:"works,omitempty"`
	Needs     string       `json:"needs,omitempty"`
	Replaces  string       `json:"replaces,omitempty"` // the date of the approval it replaces
	Note      string       `json:"note,omitempty"`
	Script    bool         `json:"script"`
	Sensitive bool         `json:"sensitive"`       // how the box starts
	Asset     string       `json:"asset,omitempty"` // what the agent suggests
	Changed   int          `json:"changed"`
	Files     []ReviewFile `json:"files"`
	Token     string       `json:"token"`

	proposal        *repository.StoredProposal
	files           []entity.SkillFile
	version, folder string // of what is shown, and Git's id of the committed folder
	secret          error
}

// SkillPanelUsecase is how the owner decides on skills in the dashboard. Only the owner's
// session reaches it.
type SkillPanelUsecase interface {
	List(ctx context.Context, query string) (SkillList, error)
	Review(ctx context.Context, id string) (SkillReview, error)
	// Approve commits and approves what Review showed with this token, or returns
	// ErrSkillChanged. The owner has to choose the asset: ErrBadAsset if it is none there is.
	Approve(ctx context.Context, id, token, asset string, sensitive bool) error
	Reject(ctx context.Context, id, token string) error
	Remove(ctx context.Context, name string) error
}

type skillPanelUsecaseImpl struct {
	c    SkillPanelUsecaseConfig
	list SkillApprovalUsecase
	mu   sync.Mutex // one decision at a time
}

// SkillPanelUsecaseConfig wires a SkillPanelUsecase.
type SkillPanelUsecaseConfig struct {
	HivestashDBReader       repository.HivestashDBReader
	SearchIndexRepository   repository.SearchIndexRepository
	SkillApprovalRepository repository.SkillApprovalRepository
	SkillProposalRepository repository.SkillProposalRepository
	CommitterClient         client.CommitterClient
}

// NewSkillPanelUsecase returns the usecase.
func NewSkillPanelUsecase(c SkillPanelUsecaseConfig) SkillPanelUsecase {
	return &skillPanelUsecaseImpl{c: c, list: NewSkillApprovalUsecase(c.HivestashDBReader, c.SkillApprovalRepository)}
}

// loadable returns the skills agents can load, sensitive ones included.
func loadable(ctx context.Context, knowledge repository.HivestashDBReader, approvals repository.SkillApprovalRepository) ([]entity.Skill, error) {
	approved, err := approvals.Approved()
	if err != nil {
		log.Print(err) // and the list is empty
	}
	if len(approved) == 0 {
		return nil, nil
	}
	committed, err := knowledge.CommittedSkills(ctx)
	if err != nil {
		return nil, err
	}
	return approvedOnly(committed, approved), nil
}

func skillDocuments(skills []entity.Skill) []entity.Document {
	docs := make([]entity.Document, len(skills))
	for i, s := range skills {
		docs[i] = entity.Document{Path: "skills/" + s.Name + "/SKILL.md", ID: "skill-" + s.Name, Title: s.Name, Type: "skill",
			Sensitive: s.Sensitive, Asset: s.Asset, Text: s.Files[0].Text}
	}
	return docs
}

// state reads what is committed, the owner's list and the proposals.
func (u *skillPanelUsecaseImpl) state(ctx context.Context) (map[string]entity.Skill, map[string]entity.SkillApproval, error) {
	skills, err := u.c.HivestashDBReader.CommittedSkills(ctx)
	if err != nil {
		log.Print(err)
		return nil, nil, errorlist.ErrKnowledgeBase
	}
	committed := map[string]entity.Skill{}
	for _, s := range skills {
		committed[s.Name] = s
	}
	approved, err := u.c.SkillApprovalRepository.Approved()
	if err != nil {
		log.Print(err)
	}
	return committed, approved, nil
}

func (u *skillPanelUsecaseImpl) List(ctx context.Context, query string) (SkillList, error) {
	out := SkillList{Waiting: []WaitingSkill{}, Skills: []ListedSkill{}}
	committed, approved, err := u.state(ctx)
	if err != nil {
		return out, err
	}
	proposals, err := u.c.SkillProposalRepository.All()
	if err != nil {
		return out, err
	}
	slices.SortFunc(proposals, func(a, b repository.StoredProposal) int {
		return cmp.Or(b.Proposed.Compare(a.Proposed), strings.Compare(a.ID, b.ID))
	})
	waiting := map[string]bool{} // versions that a proposal shows already
	for _, p := range proposals {
		s, err := vault.ProposedSkill(p.Name, p.Files)
		if err != nil {
			log.Printf("skill proposal %q left out: %v", p.Name, err)
			continue
		}
		waiting[p.Name+" "+s.Version] = true
		kind := "new"
		if _, ok := approved[p.Name]; ok {
			kind = "update"
		}
		out.Waiting = append(out.Waiting, WaitingSkill{ID: p.ID, Name: p.Name, Description: vault.Visible(s.Description),
			Kind: kind, From: vault.Visible(p.Author), Proposed: &p.Proposed})
	}
	var shown []entity.Skill
	for _, name := range slices.Sorted(maps.Keys(committed)) {
		s := committed[name]
		if a, ok := approved[name]; ok && a.Version == s.Version {
			shown = append(shown, approvedOnly([]entity.Skill{s}, approved)...)
		} else if !waiting[name+" "+s.Version] {
			out.Waiting = append(out.Waiting, WaitingSkill{ID: committedID + name, Name: name,
				Description: vault.Visible(s.Description), Kind: "unapproved"})
		}
	}
	docs := skillDocuments(shown)
	if strings.TrimSpace(query) != "" {
		hits, err := u.c.SearchIndexRepository.Search(ctx, docs, query)
		if err != nil {
			return out, err
		}
		docs = docs[:0]
		for _, h := range hits {
			docs = append(docs, h.Document)
		}
	}
	for _, d := range docs {
		s := committed[d.Title]
		out.Skills = append(out.Skills, ListedSkill{Name: d.Title, Description: vault.Visible(s.Description),
			Date: approved[d.Title].Date, Sensitive: d.Sensitive, Asset: d.Asset})
	}
	return out, nil
}

// hasScript reports whether a file looks like something to run.
func hasScript(files []entity.SkillFile) bool {
	return slices.ContainsFunc(files, func(f entity.SkillFile) bool {
		switch strings.ToLower(path.Ext(f.Path)) {
		case ".sh", ".bash", ".zsh", ".fish", ".py", ".js", ".mjs", ".cjs", ".ts", ".rb", ".pl", ".php", ".ps1", ".bat", ".cmd":
			return true
		}
		return strings.HasPrefix(strings.ToLower(f.Path), "scripts/") || strings.HasPrefix(f.Text, "#!")
	})
}

func (u *skillPanelUsecaseImpl) Review(ctx context.Context, id string) (SkillReview, error) {
	r := SkillReview{WaitingSkill: WaitingSkill{ID: id}}
	committed, approved, err := u.state(ctx)
	if err != nil {
		return r, err
	}
	var s entity.Skill // what is to be decided on
	name, byHand := strings.CutPrefix(id, committedID)
	if byHand {
		var ok bool
		if s, ok = committed[name]; !ok || approved[name].Version == s.Version {
			return r, errorlist.ErrNoSuchSkill
		}
		r.Kind, r.Sensitive = "unapproved", s.Sensitive
		r.Note = "These files were committed but nobody approved them, so agents cannot load them."
	} else {
		p, err := u.c.SkillProposalRepository.Get(id)
		if err != nil {
			return r, err
		}
		name, r.proposal = p.Name, &p
		if s, err = vault.ProposedSkill(p.Name, p.Files); err != nil {
			log.Print(err)
			return r, errorlist.ErrNoSuchSkill
		}
		r.Kind, r.From, r.Proposed = "new", vault.Visible(p.Author), &p.Proposed
		r.Source, r.Asset = vault.Visible(p.Source), vault.Visible(p.Asset)
		r.Works = vault.Visible(strings.Join(p.WorksWith, ", "))
		r.Needs = vault.Visible(strings.Join(p.Needs, ", "))
		// Ticked unless normal is what was said: also when the file names a sensitivity that is not.
		r.Sensitive = p.Sensitivity == "sensitive" || s.Sensitive && (p.Sensitivity == "" || strings.Contains(s.Files[0].Text, "sensitivity:"))
	}
	r.Name, r.Description, r.files, r.version = name, vault.Visible(s.Description), s.Files, s.Version
	now, isCommitted := committed[name]
	folder, there, err := u.c.HivestashDBReader.SkillFolder(ctx, name)
	if err != nil {
		log.Print(err)
		return r, errorlist.ErrKnowledgeBase
	}
	r.folder = folder

	// Lines are marked as unchanged only against a version the owner approved.
	var before []entity.SkillFile
	if a, ok := approved[name]; ok {
		r.Sensitive = r.Sensitive || a.Sensitive != nil && *a.Sensitive
		if !byHand {
			r.Kind = "update"
		}
		approvedNow := isCommitted && a.Version == now.Version
		// What was chosen before is not known: tick the box.
		r.Sensitive = r.Sensitive || a.Sensitive == nil && (byHand || !approvedNow)
		if approvedNow {
			before, r.Replaces = now.Files, a.Date
			r.Sensitive = r.Sensitive || approvedOnly([]entity.Skill{now}, approved)[0].Sensitive
		}
	}
	if !byHand && before == nil {
		switch {
		case isCommitted && now.Version == s.Version:
			r.Note = "These exact files are committed but their approval was not recorded. Approve to record it."
		case isCommitted:
			r.Note = "A different copy is committed but not approved, so every file is shown as new."
		case r.Kind == "update":
			r.Note = "The approved version is no longer committed, so every file is shown as new."
		}
	}
	// A hand commit has not been through the scan that a proposal has.
	if err := scanSkill(s.Files, ""); err != nil {
		r.secret = err
		r.Note = "It cannot be approved: " + err.Error() + "."
	}
	r.Script = hasScript(s.Files)
	r.Files, r.Changed = reviewFiles(before, s.Files)
	if !byHand && before == nil {
		if lost := lostFiles(there, s.Files); len(lost) > 0 {
			r.Files = append(r.Files, lost...)
			r.Note = strings.TrimSpace(r.Note + " Approve deletes or replaces files committed in this folder that nobody approved. They are shown below.")
		}
	}

	shown, err := json.Marshal([]any{id, r.proposal, r.version, r.folder, approved[name]})
	if err != nil {
		return r, err
	}
	sum := sha256.Sum256(shown)
	r.Token = hex.EncodeToString(sum[:])
	return r, nil
}

// reviewFiles lays the two versions side by side: SKILL.md first, then by path.
func reviewFiles(before, after []entity.SkillFile) (files []ReviewFile, changed int) {
	old, now := map[string]string{}, map[string]string{}
	for _, f := range before {
		old[f.Path] = f.Text
	}
	for _, f := range after {
		now[f.Path] = f.Text
	}
	paths := slices.Sorted(maps.Keys(now))
	for p := range old {
		if _, ok := now[p]; !ok {
			paths = append(paths, p)
		}
	}
	slices.SortFunc(paths, func(a, b string) int {
		main := func(p string) int {
			if p == "SKILL.md" {
				return 0
			}
			return 1
		}
		return cmp.Or(cmp.Compare(main(a), main(b)), strings.Compare(a, b))
	})
	for _, p := range paths {
		was, existed := old[p]
		text, exists := now[p]
		status := "same"
		switch {
		case !existed:
			status = "new"
		case !exists:
			status = "deleted"
		case was != text:
			status = "changed"
		}
		if status != "same" {
			changed++
		}
		files = append(files, ReviewFile{Path: vault.Visible(p), Status: status, Lines: diffLines(was, text)})
	}
	return files, changed
}

// lostFiles are the committed files that committing these would delete or replace.
func lostFiles(committed []entity.CommittedFile, proposed []entity.SkillFile) []ReviewFile {
	var lost []ReviewFile
	for _, f := range committed {
		status := "will be deleted"
		if i := slices.IndexFunc(proposed, func(p entity.SkillFile) bool { return p.Path == f.Path }); i >= 0 {
			if f.Unshown == "" && proposed[i].Text == f.Text {
				continue
			}
			status = "will be replaced"
		}
		lines := diffLines(f.Text, "")
		if lines == nil {
			lines = []DiffLine{}
		}
		lost = append(lost, ReviewFile{Path: vault.Visible(f.Path), Status: status, Lines: lines, Unshown: f.Unshown})
	}
	return lost
}

// current is Review, if what it shows is still what the token stands for.
func (u *skillPanelUsecaseImpl) current(ctx context.Context, id, token string) (SkillReview, error) {
	r, err := u.Review(ctx, id)
	if errors.Is(err, errorlist.ErrNoSuchSkill) || err == nil && r.Token != token {
		return r, errorlist.ErrSkillChanged
	}
	return r, err
}

// oneLine keeps an agent's text from adding lines of its own to a commit message.
func oneLine(text string) string { return strings.Join(strings.Fields(vault.Visible(text)), " ") }

// Approve commits the files and then records the version. Until it is recorded nothing of it is
// served, and approving again finishes the work.
func (u *skillPanelUsecaseImpl) Approve(ctx context.Context, id, token, asset string, sensitive bool) error {
	if !slices.Contains(u.c.HivestashDBReader.Assets(), asset) { // before anything is committed
		return errorlist.ErrBadAsset
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	r, err := u.current(ctx, id, token)
	if err != nil {
		return err
	}
	if r.secret != nil {
		return r.secret
	}
	if r.proposal != nil {
		verb := map[bool]string{false: "add", true: "update"}[r.folder != ""]
		message := fmt.Sprintf("%s skill %s\n\nProposed by: %s\nSource: %s\nWorks with: %s\nNeeds: %s",
			verb, r.Name, oneLine(r.From), oneLine(r.Source), oneLine(r.Works), oneLine(r.Needs))
		err := u.c.CommitterClient.Skill(ctx, entity.SkillChange{Name: r.Name, Files: r.files, Base: r.folder, Message: message})
		if errors.Is(err, errorlist.ErrChanged) {
			return errorlist.ErrSkillChanged
		}
		if errors.Is(err, errorlist.ErrUncommitted) {
			return err
		}
		if err != nil {
			log.Print(err)
			return errorlist.ErrCommitFailed
		}
	}
	if err := u.list.Approve(context.WithoutCancel(ctx), r.Name, r.version, asset, &sensitive); err != nil {
		log.Print(err)
		return errorlist.ErrNotRecorded
	}
	if r.proposal != nil {
		if err := u.c.SkillProposalRepository.Delete(*r.proposal); err != nil {
			log.Print(err) // it is approved; the leftover can be rejected
		}
	}
	return nil
}

func (u *skillPanelUsecaseImpl) Reject(ctx context.Context, id, token string) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	r, err := u.current(ctx, id, token)
	if err != nil {
		return err
	}
	if r.proposal == nil {
		return errorlist.ErrNoSuchSkill // a commit is removed, not rejected
	}
	return u.c.SkillProposalRepository.Delete(*r.proposal)
}

// Remove withdraws the approval first, so that agents lose the skill even if deleting fails.
func (u *skillPanelUsecaseImpl) Remove(ctx context.Context, name string) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if !vault.SkillName(name) {
		return errorlist.ErrNoSuchSkill
	}
	approved, err := u.c.SkillApprovalRepository.Approved()
	if err != nil {
		return err
	}
	if _, ok := approved[name]; ok {
		if err := u.list.Withdraw(name); err != nil {
			return err
		}
	}
	if err := u.c.CommitterClient.Skill(ctx, entity.SkillChange{Name: name, Message: "remove skill " + name}); err != nil {
		log.Print(err)
		if errors.Is(err, errorlist.ErrUncommitted) {
			return err
		}
		return errorlist.ErrNotDeleted
	}
	return nil
}
