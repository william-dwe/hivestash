package entity

import "time"

// Note is a captured note. Author comes from the sign-in, never from the agent's text.
type Note struct {
	Text       string `json:"text"`
	Source     string `json:"source"`
	Author     string `json:"author"`
	Sensitive  bool   `json:"sensitive"`
	RequestKey string `json:"request_key"`
}

// Agent is a client that holds a sign-in.
type Agent struct {
	Client string    `json:"client"`
	Name   string    `json:"name"`
	Since  time.Time `json:"since"` // its latest sign-in or renewal
	Scopes []string  `json:"scopes"`
}
