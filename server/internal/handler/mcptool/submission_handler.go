package mcptool

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// SubmissionHandler serves the tool that takes what an agent hands in.
type SubmissionHandler struct{ capture usecase.CaptureUsecase }

// NewSubmissionHandler returns the handler.
func NewSubmissionHandler(capture usecase.CaptureUsecase) *SubmissionHandler {
	return &SubmissionHandler{capture}
}

// Register adds capture.
func (h *SubmissionHandler) Register(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "capture", Description: "Save a note to the inbox. Say whether it is normal or sensitive."}, h.Capture)
}

type captureArgs struct {
	Text        string `json:"text"`
	Source      string `json:"source" jsonschema:"where this came from, at most 2000 bytes"`
	Sensitivity string `json:"sensitivity,omitempty" jsonschema:"normal or sensitive; missing counts as sensitive"`
	RequestKey  string `json:"request_key,omitempty" jsonschema:"the same key never saves twice; at most 200 bytes"`
}

// Capture is capture.
func (h *SubmissionHandler) Capture(ctx context.Context, req *mcp.CallToolRequest, a captureArgs) (*mcp.CallToolResult, any, error) {
	id, err := h.capture.Capture(ctx, agentFrom(req), usecase.CaptureInput{Text: a.Text, Source: a.Source,
		Sensitivity: a.Sensitivity, RequestKey: a.RequestKey})
	if err != nil {
		return nil, nil, err
	}
	return result("Saved as " + id), nil, nil
}
