package mcptool

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// ProposalHandler serves the tool that takes a skill an agent proposes.
type ProposalHandler struct {
	proposals usecase.SkillProposalUsecase
}

// NewProposalHandler returns the handler.
func NewProposalHandler(proposals usecase.SkillProposalUsecase) *ProposalHandler {
	return &ProposalHandler{proposals}
}

// Register adds propose_skill.
func (h *ProposalHandler) Register(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "propose_skill", Description: "Propose a new skill, or a change to one, for the owner to review. " +
		"Give every file the skill is to have: one you leave out is deleted. Nobody can load it until the owner approves it. " +
		"Proposing the same name again replaces your waiting proposal. Needs the read and write permission."}, h.Propose)
}

type proposedFile struct {
	Path    string `json:"path" jsonschema:"within the skill's folder, such as SKILL.md or scripts/run.sh"`
	Content string `json:"content" jsonschema:"the whole file, as text"`
}

type proposalArgs struct {
	Name        string         `json:"name" jsonschema:"lowercase letters, digits and hyphens; the same as in SKILL.md"`
	Files       []proposedFile `json:"files" jsonschema:"SKILL.md, with name and description in its front matter, and any others"`
	Source      string         `json:"source" jsonschema:"where this came from, at most 2000 bytes"`
	WorksWith   []string       `json:"works_with,omitempty" jsonschema:"the agents it works with"`
	Needs       []string       `json:"needs,omitempty" jsonschema:"operating systems, programs and tools it needs"`
	Sensitivity string         `json:"sensitivity,omitempty" jsonschema:"normal or sensitive; missing counts as sensitive"`
	Asset       string         `json:"asset,omitempty" jsonschema:"one of the assets get_rules lists; may be left out if there is only one"`
}

// Propose is propose_skill.
func (h *ProposalHandler) Propose(_ context.Context, req *mcp.CallToolRequest, a proposalArgs) (*mcp.CallToolResult, any, error) {
	files := make([]entity.SkillFile, len(a.Files))
	for i, f := range a.Files {
		files[i] = entity.SkillFile{Path: f.Path, Text: f.Content}
	}
	err := h.proposals.Propose(agentFrom(req), usecase.SkillProposalInput{Name: a.Name, Files: files, Source: a.Source,
		WorksWith: a.WorksWith, Needs: a.Needs, Sensitivity: a.Sensitivity, Asset: a.Asset})
	if err != nil {
		return nil, nil, err
	}
	return result("Proposed. It waits for the owner; agents cannot load it until the owner approves it."), nil, nil
}
