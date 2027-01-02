package mcptool

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ListSkills is list_skills.
func (h *DocumentHandler) ListSkills(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	skills, err := h.knowledge.Skills(ctx, agentFrom(req))
	if err != nil {
		return nil, nil, err
	}
	var out strings.Builder
	for _, s := range skills {
		fmt.Fprintf(&out, "%s | version: %s\n%s\n\n", s.Name, s.Version, s.Description)
	}
	if out.Len() == 0 {
		return result("No skills."), nil, nil
	}
	return result(out.String()), nil, nil
}

type skillArgs struct {
	Name string `json:"name" jsonschema:"a name from list_skills"`
}

// GetSkill is get_skill. Each file is its own block, so that no file's text can pass for
// the start of another.
func (h *DocumentHandler) GetSkill(ctx context.Context, req *mcp.CallToolRequest, a skillArgs) (*mcp.CallToolResult, any, error) {
	s, err := h.knowledge.Skill(ctx, agentFrom(req), a.Name)
	if err != nil {
		return nil, nil, err
	}
	out := result(fmt.Sprintf("skill: %s\nversion: %s\nfiles: %d\n", s.Name, s.Version, len(s.Files)))
	for _, f := range s.Files {
		out.Content = append(out.Content, &mcp.TextContent{Text: "path: " + f.Path + "\n\n" + f.Text})
	}
	return out, nil, nil
}
