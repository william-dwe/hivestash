package repository

import "github.com/william-dwe/hivestash/server/internal/entity"

// AgentRepository lists and signs out the agents in one address's sign-in records.
type AgentRepository interface {
	Agents() ([]entity.Agent, error)
	Revoke(client string) error
}

type agentRepositoryImpl struct{ database string }

// NewAgentRepository reads the records at database.
func NewAgentRepository(database string) AgentRepository { return agentRepositoryImpl{database} }

func (r agentRepositoryImpl) Agents() ([]entity.Agent, error) { return Agents(r.database) }

func (r agentRepositoryImpl) Revoke(client string) error { return Revoke(r.database, client) }
