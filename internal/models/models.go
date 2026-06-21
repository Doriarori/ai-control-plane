package models

import "time"

type AgentStatus string

const (
	AgentStatusActive AgentStatus = "active"
	AgentStatusPaused AgentStatus = "paused"
)

type ActionStatus string

const (
	ActionStatusPending   ActionStatus = "pending"
	ActionStatusApproved  ActionStatus = "approved"
	ActionStatusDenied    ActionStatus = "denied"
	ActionStatusCompleted ActionStatus = "completed"
	ActionStatusFailed    ActionStatus = "failed"
	ActionStatusCancelled ActionStatus = "cancelled"
)

type PolicyDecision string

const (
	PolicyDecisionAllow          PolicyDecision = "allow"
	PolicyDecisionRequireApproval PolicyDecision = "require_approval"
	PolicyDecisionDeny           PolicyDecision = "deny"
)

type Environment string

const (
	EnvAny     Environment = "*"
	EnvStaging Environment = "staging"
	EnvProd    Environment = "prod"
)

// Agent is a registered autonomous agent with an MCP endpoint.
type Agent struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	MCPEndpoint string      `json:"mcp_endpoint"` // upstream MCP server URL
	PolicyID    string      `json:"policy_id"`
	Status      AgentStatus `json:"status"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

// Policy defines what an agent is allowed to do.
type Policy struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Rules       []PolicyRule `json:"rules"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

// PolicyRule defines a single rule within a policy.
// Rules are evaluated in order; first match wins.
type PolicyRule struct {
	// ToolPattern is a glob pattern matched against the tool name (e.g. "prod.*", "*")
	ToolPattern string         `json:"tool_pattern"`
	// Environment restricts the rule to a specific environment (staging/prod/*)
	Environment Environment    `json:"environment"`
	Decision    PolicyDecision `json:"decision"`
	Reason      string         `json:"reason,omitempty"`
}

// Action is a single tool call attempted by an agent, with its governance outcome.
type Action struct {
	ID          string                 `json:"id"`
	AgentID     string                 `json:"agent_id"`
	AgentName   string                 `json:"agent_name,omitempty"`
	Tool        string                 `json:"tool"`
	Arguments   map[string]interface{} `json:"arguments"`
	Status      ActionStatus           `json:"status"`
	Decision    PolicyDecision         `json:"decision"`
	MatchedRule *PolicyRule            `json:"matched_rule,omitempty"`
	BlastRadius string                 `json:"blast_radius,omitempty"`
	RequestedAt time.Time              `json:"requested_at"`
	ResolvedAt  *time.Time             `json:"resolved_at,omitempty"`
	ResolvedBy  string                 `json:"resolved_by,omitempty"`
	Result      interface{}            `json:"result,omitempty"`
	Error       string                 `json:"error,omitempty"`
	// SlackMsgTS is the Slack message timestamp, used to update the approval message.
	SlackMsgTS string `json:"slack_msg_ts,omitempty"`
	SlackChannel string `json:"slack_channel,omitempty"`
}

// MCPRequest is the JSON-RPC envelope sent by an agent to the MCP gateway.
type MCPRequest struct {
	JSONRPC string                 `json:"jsonrpc"`
	ID      interface{}            `json:"id"`
	Method  string                 `json:"method"`
	Params  map[string]interface{} `json:"params"`
}

// MCPResponse is the JSON-RPC response returned by the gateway or the upstream server.
type MCPResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id"`
	Result  interface{} `json:"result,omitempty"`
	Error   *MCPError   `json:"error,omitempty"`
}

type MCPError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// ApprovalEvent is emitted by the approval workflow.
type ApprovalEvent struct {
	ActionID string
	Approved bool
	By       string
}
