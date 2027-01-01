package usecase

import (
	"slices"
	"strings"

	"github.com/william-dwe/hivestash/server/internal/vault"
)

// DiffLine is one line of a file under review. Op is " " for a line of both versions, "+"
// for an added one and "-" for a deleted one.
type DiffLine struct {
	Op    string `json:"op"`
	Text  string `json:"text"`
	NoEOL bool   `json:"noeol,omitempty"` // the file ends without a new line here
}

// maxDiffCells bounds the work of matching two files. Beyond it the changed middle is shown
// as all deleted and all added, which is still every line.
const maxDiffCells = 4 << 20

// diffLines returns every line of both texts. Hidden characters are written out.
func diffLines(before, after string) []DiffLine {
	split := func(s string) []string {
		lines := strings.SplitAfter(s, "\n")
		if lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		return lines
	}
	a, b := split(before), split(after)
	var out []DiffLine
	put := func(op string, lines ...string) {
		for _, l := range lines {
			text, ended := strings.CutSuffix(l, "\n")
			out = append(out, DiffLine{Op: op, Text: vault.Visible(text), NoEOL: !ended})
		}
	}
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	end := 0
	for end < len(a)-start && end < len(b)-start && a[len(a)-1-end] == b[len(b)-1-end] {
		end++
	}
	put(" ", a[:start]...)
	x, y := a[start:len(a)-end], b[start:len(b)-end]
	if len(x) > 0 && len(y) > 0 && len(x) <= maxDiffCells/len(y) {
		// common[i][j] is how many lines x[i:] and y[j:] share, in order.
		common := make([][]int32, len(x)+1)
		for i := range common {
			common[i] = make([]int32, len(y)+1)
		}
		for i := len(x) - 1; i >= 0; i-- {
			for j := len(y) - 1; j >= 0; j-- {
				if x[i] == y[j] {
					common[i][j] = common[i+1][j+1] + 1
				} else {
					common[i][j] = max(common[i+1][j], common[i][j+1])
				}
			}
		}
		i, j := 0, 0
		for i < len(x) && j < len(y) {
			switch {
			case x[i] == y[j]:
				put(" ", x[i])
				i, j = i+1, j+1
			case common[i+1][j] >= common[i][j+1]:
				put("-", x[i])
				i++
			default:
				put("+", y[j])
				j++
			}
		}
		x, y = x[i:], y[j:]
	}
	put("-", x...)
	put("+", y...)
	put(" ", a[len(a)-end:]...)
	return slices.Clip(out)
}
