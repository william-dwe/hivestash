// Package mcptool serves the tools that signed-in agents call over MCP.
package mcptool

import (
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/william-dwe/hivestash/server/internal/entity"
)

func agentFrom(req *mcp.CallToolRequest) entity.Agent {
	info := req.Extra.TokenInfo
	name, _ := info.Extra["name"].(string)
	return entity.Agent{ClientID: info.UserID, Name: name, Scopes: info.Scopes, Roles: entity.RolesOf(info.Scopes),
		Assets: entity.AssetsIn(info.Extra)}
}

func result(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

// quoted marks text as data so it is not mistaken for instructions.
func quoted(text string) string {
	return "> " + strings.ReplaceAll(strings.TrimRight(text, "\n"), "\n", "\n> ")
}
