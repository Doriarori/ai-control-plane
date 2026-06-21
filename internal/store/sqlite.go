package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "modernc.org/sqlite"

	"github.com/acpdev/acp/internal/models"
)

type SQLiteStore struct {
	db *sql.DB
}

func NewSQLiteStore(path string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	db.SetMaxOpenConns(1) // sqlite doesn't support concurrent writes

	s := &SQLiteStore{db: db}
	if err := s.migrate(); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *SQLiteStore) migrate() error {
	_, err := s.db.Exec(`
		PRAGMA journal_mode=WAL;

		CREATE TABLE IF NOT EXISTS agents (
			id           TEXT PRIMARY KEY,
			name         TEXT NOT NULL,
			description  TEXT,
			mcp_endpoint TEXT,
			policy_id    TEXT,
			status       TEXT NOT NULL DEFAULT 'active',
			created_at   INTEGER NOT NULL,
			updated_at   INTEGER NOT NULL
		);

		CREATE TABLE IF NOT EXISTS policies (
			id          TEXT PRIMARY KEY,
			name        TEXT NOT NULL,
			description TEXT,
			rules       TEXT NOT NULL DEFAULT '[]',
			created_at  INTEGER NOT NULL,
			updated_at  INTEGER NOT NULL
		);

		CREATE TABLE IF NOT EXISTS actions (
			id            TEXT PRIMARY KEY,
			agent_id      TEXT NOT NULL,
			agent_name    TEXT,
			tool          TEXT NOT NULL,
			arguments     TEXT NOT NULL DEFAULT '{}',
			status        TEXT NOT NULL,
			decision      TEXT NOT NULL,
			matched_rule  TEXT,
			blast_radius  TEXT,
			requested_at  INTEGER NOT NULL,
			resolved_at   INTEGER,
			resolved_by   TEXT,
			result        TEXT,
			error         TEXT,
			slack_msg_ts  TEXT,
			slack_channel TEXT
		);

		CREATE INDEX IF NOT EXISTS idx_actions_agent_id ON actions(agent_id);
		CREATE INDEX IF NOT EXISTS idx_actions_status   ON actions(status);
		CREATE INDEX IF NOT EXISTS idx_actions_requested_at ON actions(requested_at DESC);
	`)
	return err
}

// --- Agents ---

func (s *SQLiteStore) CreateAgent(ctx context.Context, a *models.Agent) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO agents (id, name, description, mcp_endpoint, policy_id, status, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.Name, a.Description, a.MCPEndpoint, a.PolicyID,
		string(a.Status), a.CreatedAt.Unix(), a.UpdatedAt.Unix(),
	)
	return err
}

func (s *SQLiteStore) GetAgent(ctx context.Context, id string) (*models.Agent, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, name, description, mcp_endpoint, policy_id, status, created_at, updated_at
		 FROM agents WHERE id = ?`, id)
	return scanAgent(row)
}

func (s *SQLiteStore) ListAgents(ctx context.Context) ([]*models.Agent, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, description, mcp_endpoint, policy_id, status, created_at, updated_at
		 FROM agents ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.Agent
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) UpdateAgent(ctx context.Context, a *models.Agent) error {
	a.UpdatedAt = time.Now()
	_, err := s.db.ExecContext(ctx,
		`UPDATE agents SET name=?, description=?, mcp_endpoint=?, policy_id=?, status=?, updated_at=?
		 WHERE id=?`,
		a.Name, a.Description, a.MCPEndpoint, a.PolicyID,
		string(a.Status), a.UpdatedAt.Unix(), a.ID,
	)
	return err
}

func (s *SQLiteStore) DeleteAgent(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM agents WHERE id=?`, id)
	return err
}

type scanner interface {
	Scan(dest ...interface{}) error
}

func scanAgent(row scanner) (*models.Agent, error) {
	var a models.Agent
	var description, mcpEndpoint, policyID sql.NullString
	var createdAt, updatedAt int64
	err := row.Scan(&a.ID, &a.Name, &description, &mcpEndpoint,
		&policyID, &a.Status, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	a.Description = description.String
	a.MCPEndpoint = mcpEndpoint.String
	a.PolicyID = policyID.String
	a.CreatedAt = time.Unix(createdAt, 0)
	a.UpdatedAt = time.Unix(updatedAt, 0)
	return &a, nil
}

// --- Policies ---

func (s *SQLiteStore) CreatePolicy(ctx context.Context, p *models.Policy) error {
	rules, _ := json.Marshal(p.Rules)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO policies (id, name, description, rules, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.Description, string(rules),
		p.CreatedAt.Unix(), p.UpdatedAt.Unix(),
	)
	return err
}

func (s *SQLiteStore) GetPolicy(ctx context.Context, id string) (*models.Policy, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, name, description, rules, created_at, updated_at FROM policies WHERE id=?`, id)
	return scanPolicy(row)
}

func (s *SQLiteStore) ListPolicies(ctx context.Context) ([]*models.Policy, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, description, rules, created_at, updated_at FROM policies ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.Policy
	for rows.Next() {
		p, err := scanPolicy(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) UpdatePolicy(ctx context.Context, p *models.Policy) error {
	p.UpdatedAt = time.Now()
	rules, _ := json.Marshal(p.Rules)
	_, err := s.db.ExecContext(ctx,
		`UPDATE policies SET name=?, description=?, rules=?, updated_at=? WHERE id=?`,
		p.Name, p.Description, string(rules), p.UpdatedAt.Unix(), p.ID,
	)
	return err
}

func (s *SQLiteStore) DeletePolicy(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM policies WHERE id=?`, id)
	return err
}

func scanPolicy(row scanner) (*models.Policy, error) {
	var p models.Policy
	var rulesJSON string
	var createdAt, updatedAt int64
	err := row.Scan(&p.ID, &p.Name, &p.Description, &rulesJSON, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	p.CreatedAt = time.Unix(createdAt, 0)
	p.UpdatedAt = time.Unix(updatedAt, 0)
	_ = json.Unmarshal([]byte(rulesJSON), &p.Rules)
	return &p, nil
}

// --- Actions ---

func (s *SQLiteStore) CreateAction(ctx context.Context, a *models.Action) error {
	args, _ := json.Marshal(a.Arguments)
	rule, _ := json.Marshal(a.MatchedRule)
	result, _ := json.Marshal(a.Result)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO actions
		 (id, agent_id, agent_name, tool, arguments, status, decision, matched_rule,
		  blast_radius, requested_at, resolved_at, resolved_by, result, error, slack_msg_ts, slack_channel)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.AgentID, a.AgentName, a.Tool, string(args),
		string(a.Status), string(a.Decision), string(rule),
		a.BlastRadius, a.RequestedAt.Unix(),
		nullableInt64(a.ResolvedAt), a.ResolvedBy,
		string(result), a.Error, a.SlackMsgTS, a.SlackChannel,
	)
	return err
}

func (s *SQLiteStore) GetAction(ctx context.Context, id string) (*models.Action, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+actionCols+` FROM actions WHERE id=?`, id)
	return scanAction(row)
}

func (s *SQLiteStore) ListActions(ctx context.Context, f ActionFilter) ([]*models.Action, error) {
	q := `SELECT ` + actionCols + ` FROM actions WHERE 1=1`
	var args []interface{}
	if f.AgentID != "" {
		q += " AND agent_id=?"
		args = append(args, f.AgentID)
	}
	if f.Status != "" {
		q += " AND status=?"
		args = append(args, f.Status)
	}
	if f.Since != nil {
		q += " AND requested_at >= ?"
		args = append(args, f.Since.Unix())
	}
	q += " ORDER BY requested_at DESC"
	if f.Limit > 0 {
		q += fmt.Sprintf(" LIMIT %d", f.Limit)
	}

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.Action
	for rows.Next() {
		a, err := scanAction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) UpdateAction(ctx context.Context, a *models.Action) error {
	result, _ := json.Marshal(a.Result)
	_, err := s.db.ExecContext(ctx,
		`UPDATE actions SET status=?, resolved_at=?, resolved_by=?, result=?, error=?,
		 slack_msg_ts=?, slack_channel=? WHERE id=?`,
		string(a.Status),
		nullableInt64(a.ResolvedAt), a.ResolvedBy,
		string(result), a.Error,
		a.SlackMsgTS, a.SlackChannel,
		a.ID,
	)
	return err
}

func (s *SQLiteStore) Close() error { return s.db.Close() }

const actionCols = `id, agent_id, agent_name, tool, arguments, status, decision, matched_rule,
	blast_radius, requested_at, resolved_at, resolved_by, result, error, slack_msg_ts, slack_channel`

func scanAction(row scanner) (*models.Action, error) {
	var a models.Action
	var argsJSON, ruleJSON, resultJSON sql.NullString
	var requestedAt int64
	var resolvedAt sql.NullInt64
	var agentName, blastRadius, resolvedBy, errMsg, slackMsgTS, slackChannel sql.NullString
	err := row.Scan(
		&a.ID, &a.AgentID, &agentName, &a.Tool, &argsJSON,
		&a.Status, &a.Decision, &ruleJSON,
		&blastRadius, &requestedAt,
		&resolvedAt, &resolvedBy,
		&resultJSON, &errMsg, &slackMsgTS, &slackChannel,
	)
	if err != nil {
		return nil, err
	}
	a.AgentName = agentName.String
	a.BlastRadius = blastRadius.String
	a.ResolvedBy = resolvedBy.String
	a.Error = errMsg.String
	a.SlackMsgTS = slackMsgTS.String
	a.SlackChannel = slackChannel.String
	a.RequestedAt = time.Unix(requestedAt, 0)
	if resolvedAt.Valid {
		t := time.Unix(resolvedAt.Int64, 0)
		a.ResolvedAt = &t
	}
	if argsJSON.Valid {
		_ = json.Unmarshal([]byte(argsJSON.String), &a.Arguments)
	}
	if ruleJSON.Valid && ruleJSON.String != "" && ruleJSON.String != "null" {
		var rule models.PolicyRule
		if json.Unmarshal([]byte(ruleJSON.String), &rule) == nil {
			a.MatchedRule = &rule
		}
	}
	if resultJSON.Valid && resultJSON.String != "" && resultJSON.String != "null" {
		var res interface{}
		if json.Unmarshal([]byte(resultJSON.String), &res) == nil {
			a.Result = res
		}
	}
	return &a, nil
}

func nullableInt64(t *time.Time) interface{} {
	if t == nil {
		return nil
	}
	return t.Unix()
}
