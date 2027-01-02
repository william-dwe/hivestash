package entity

// Submission is what an agent hands in to be remembered. Author comes from the sign-in,
// never from the agent's text.
type Submission struct {
	Text       string `json:"text"`
	Source     string `json:"source"`
	Author     string `json:"author"`
	Sensitive  bool   `json:"sensitive"`
	Asset      string `json:"asset"`
	RequestKey string `json:"request_key"`
}

// RequestBytes is the most a request may hold so that any note of up to note bytes fits. JSON
// can write one byte as six (\u0000); the rest is for the request around the note.
func RequestBytes(note int64) int64 { return 6*min(note, 1<<40) + 1<<20 }
