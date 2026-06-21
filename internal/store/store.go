package store

import (
	"context"
	"time"

	"github.com/acpdev/acp/internal/models"
)

// Store is the persistence interface for the control plane.
type Store interface {
	// Agents
	CreateAgent(ctx context.Context, a *models.Agent) error
	GetAgent(ctx context.Context, id string) (*models.Agent, error)
	ListAgents(ctx context.Context) ([]*models.Agent, error)
	UpdateAgent(ctx context.Context, a *models.Agent) error
	DeleteAgent(ctx context.Context, id string) error

	// Policies
	CreatePolicy(ctx context.Context, p *models.Policy) error
	GetPolicy(ctx context.Context, id string) (*models.Policy, error)
	ListPolicies(ctx context.Context) ([]*models.Policy, error)
	UpdatePolicy(ctx context.Context, p *models.Policy) error
	DeletePolicy(ctx context.Context, id string) error

	// Actions
	CreateAction(ctx context.Context, a *models.Action) error
	GetAction(ctx context.Context, id string) (*models.Action, error)
	ListActions(ctx context.Context, filter ActionFilter) ([]*models.Action, error)
	UpdateAction(ctx context.Context, a *models.Action) error

	Close() error
}

type ActionFilter struct {
	AgentID string
	Status  string
	Since   *time.Time
	Limit   int
}
