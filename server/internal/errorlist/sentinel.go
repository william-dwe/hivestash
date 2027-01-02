// Package errorlist holds the errors the layers pass between each other. Their text
// is shown to clients, so it says no more than the client may know.
package errorlist

import "errors"

var (
	// ErrRefused marks a note that must not be saved.
	ErrRefused = errors.New("refused")

	ErrCannotRead    = errors.New("this connection may only save notes")
	ErrCannotSave    = errors.New("this connection is read-only and may not save notes")
	ErrNoAsset       = errors.New("the assets of this connection are not set, so it can neither read nor save anything; the owner has to set them")
	ErrNotYourAsset  = errors.New("this connection does not hold that asset") // the same whether or not it exists
	ErrEmptyQuery    = errors.New("give some words to find")
	ErrNoSuchPage    = errors.New("no such page") // hidden and missing look the same
	ErrNoSuchSection = errors.New("no such section")
	ErrNoSuchSkill   = errors.New("no such skill") // hidden, unapproved, broken and missing look the same
	ErrSkillChanged  = errors.New("the skill changed since it was shown")
	ErrCannotPropose = errors.New("proposing a skill needs the read and write permission")
	ErrNotRecorded   = errors.New("the skill was committed but its approval was not recorded")
	ErrNotDeleted    = errors.New("agents can no longer load the skill, but its files were not deleted")
	ErrUncommitted   = errors.New("the skill's folder holds changes that are not committed")
	ErrNotStored     = errors.New("the proposal could not be saved")
	ErrKnowledgeBase = errors.New("the knowledge base cannot be read")
	ErrNoCommitter   = errors.New("the committer is not reachable")
	ErrCommitFailed  = errors.New("could not save")
	ErrChanged       = errors.New("the page changed since it was read")

	ErrWrongPassword = errors.New("wrong password")
	ErrLocked        = errors.New("too many failed attempts")
)

var (
	ErrNotSignedIn = errors.New("sign in")
	ErrAgents      = errors.New("cannot read sign-ins")
	ErrBadKey      = errors.New("give a name and a permission")
	ErrBadAsset    = errors.New("the asset is not in the config of the hivestash-db")
)
