package usecase

import (
	"fmt"
	"slices"
	"strings"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/errorlist"
)

// AssetList says which assets the hivestash-db knows. None are known if it cannot tell.
type AssetList interface{ Assets() []string }

// item is what decides who may see a page, a note or a skill.
type item struct {
	asset     string // empty if missing or in doubt
	sensitive bool
}

// maySee is the one access check. Everything an agent is shown, or told is not there, goes
// through it. Only the owner's panel does not.
func maySee(agent entity.Agent, known []string, i item) bool {
	return slices.Contains(heldAssets(agent, known), i.asset) && (!i.sensitive || agent.CanSeeSensitive())
}

// mayRead and maySave are asked before anything else. Without an asset an agent gets nothing at
// all, not even the rules, whatever its roles are.
func mayRead(agent entity.Agent, known []string) error {
	if len(heldAssets(agent, known)) == 0 {
		return errorlist.ErrNoAsset
	}
	if !agent.CanRead() {
		return errorlist.ErrCannotRead
	}
	return nil
}

func maySave(agent entity.Agent, known []string) error {
	if len(heldAssets(agent, known)) == 0 {
		return errorlist.ErrNoAsset
	}
	if !agent.CanSave() {
		return errorlist.ErrCannotSave
	}
	return nil
}

// widens reports whether moving something to an asset shows it to an agent that cannot see it
// now. General counts always: it is what agents usually hold.
func widens(agents []entity.Agent, known []string, now item, to string) bool {
	then := item{asset: to, sensitive: now.sensitive}
	return to == entity.AssetGeneral || slices.ContainsFunc(agents, func(a entity.Agent) bool {
		return mayRead(a, known) == nil && maySee(a, known, then) && !maySee(a, known, now)
	})
}

// heldAssets are the agent's assets that the database knows, in order.
func heldAssets(agent entity.Agent, known []string) []string {
	var held []string
	for _, a := range agent.Assets {
		if a != "" && slices.Contains(known, a) {
			held = append(held, a)
		}
	}
	slices.Sort(held)
	return slices.Compact(held)
}

// assetFor is where something an agent hands in belongs. An agent with one asset need not say
// it. The answer never tells whether an asset the agent does not hold exists.
func assetFor(agent entity.Agent, known []string, asked string) (string, error) {
	held := heldAssets(agent, known)
	switch {
	case asked == "" && len(held) == 1:
		return held[0], nil
	case asked == "":
		return "", fmt.Errorf("%w: say which asset it belongs to: %s", errorlist.ErrRefused, strings.Join(held, ", "))
	case !slices.Contains(held, asked):
		return "", errorlist.ErrNotYourAsset
	}
	return asked, nil
}

// pickAssets checks what the owner picks for an agent: each must be known. It returns them in
// order and once, and never nil.
func pickAssets(known, picked []string) ([]string, bool) {
	out := []string{}
	for _, a := range picked {
		if a == "" || !slices.Contains(known, a) {
			return nil, false
		}
		out = append(out, a)
	}
	slices.Sort(out)
	return slices.Compact(out), true
}

// generalFirst returns the assets for the owner to pick from: general, then the rest as config
// lists them.
func generalFirst(known []string) []string {
	out := slices.Clone(known)
	slices.SortStableFunc(out, func(a, b string) int {
		rank := map[bool]int{true: 0, false: 1}
		return rank[a == entity.AssetGeneral] - rank[b == entity.AssetGeneral]
	})
	return out
}
