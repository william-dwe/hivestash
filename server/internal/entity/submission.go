package entity

// Submission is what an agent hands in to be remembered. Author comes from the sign-in,
// never from the agent's text.
type Submission struct {
	Text       string `json:"text"`
	Source     string `json:"source"`
	Author     string `json:"author"`
	Sensitive  bool   `json:"sensitive"`
	RequestKey string `json:"request_key"`
}
