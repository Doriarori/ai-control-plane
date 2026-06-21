package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/acpdev/acp/internal/approval"
	"github.com/acpdev/acp/internal/models"
	"github.com/acpdev/acp/internal/policy"
	slackclient "github.com/acpdev/acp/internal/slack"
	"github.com/acpdev/acp/internal/store"
)

// Gateway intercepts MCP JSON-RPC calls, evaluates policy, and enforces decisions.
type Gateway struct {
	store    store.Store
	policy   *policy.Engine
	approval *approval.Manager
	slack    *slackclient.Client
}

func NewGateway(
	st store.Store,
	pe *policy.Engine,
	am *approval.Manager,
	sc *slackclient.Client,
) *Gateway {
	return &Gateway{
		store:    st,
		policy:   pe,
		approval: am,
		slack:    sc,
	}
}

// Handle processes an incoming MCP call for a given agent.
// It parses the request, runs policy, and either forwards, holds for approval, or rejects.
func (g *Gateway) Handle(w http.ResponseWriter, r *http.Request, agentID string) {
	ctx := r.Context()
	w.Header().Set("Content-Type", "application/json")

	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeError(w, nil, -32700, "failed to read request body")
		return
	}

	var req models.MCPRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, nil, -32700, "invalid JSON-RPC request")
		return
	}

	// Only intercept tool calls; pass everything else through transparently.
	if req.Method != "tools/call" {
		g.forward(ctx, w, agentID, body, req.ID)
		return
	}

	agent, err := g.store.GetAgent(ctx, agentID)
	if err != nil {
		writeError(w, req.ID, -32603, "agent not found: "+agentID)
		return
	}

	if agent.Status == models.AgentStatusPaused {
		writeError(w, req.ID, -32603, "agent is paused by the control plane")
		return
	}

	// Extract tool name and args from the MCP params.
	tool := extractString(req.Params, "name")
	rawArgs, _ := req.Params["arguments"].(map[string]interface{})

	// Load policy for this agent.
	var pol *models.Policy
	if agent.PolicyID != "" {
		pol, _ = g.store.GetPolicy(ctx, agent.PolicyID)
	}

	// Evaluate policy (assume prod environment by default; can be per-agent config later).
	decision, matchedRule := g.policy.Evaluate(pol, tool, models.EnvProd)
	blastRadius := policy.EstimateBlastRadius(tool, rawArgs)

	action := &models.Action{
		ID:          uuid.New().String(),
		AgentID:     agent.ID,
		AgentName:   agent.Name,
		Tool:        tool,
		Arguments:   rawArgs,
		Status:      models.ActionStatusPending,
		Decision:    decision,
		MatchedRule: matchedRule,
		BlastRadius: blastRadius,
		RequestedAt: time.Now(),
	}

	if err := g.store.CreateAction(ctx, action); err != nil {
		writeError(w, req.ID, -32603, "failed to record action")
		return
	}

	switch decision {
	case models.PolicyDecisionDeny:
		g.resolveAction(ctx, action, models.ActionStatusDenied, "policy", nil, "denied by policy")
		writeError(w, req.ID, -32603,
			fmt.Sprintf("action denied by policy: %s", reasonFrom(matchedRule)))
		return

	case models.PolicyDecisionAllow:
		// Forward immediately and record result.
		result, fwdErr := g.forwardRaw(ctx, agentID, body)
		if fwdErr != nil {
			g.resolveAction(ctx, action, models.ActionStatusFailed, "", nil, fwdErr.Error())
			writeError(w, req.ID, -32603, "upstream error: "+fwdErr.Error())
			return
		}
		g.resolveAction(ctx, action, models.ActionStatusCompleted, "", result, "")
		w.Write(result)
		return

	case models.PolicyDecisionRequireApproval:
		// Send Slack notification and block.
		msgTS, slackErr := g.slack.SendApprovalRequest(action)
		if slackErr == nil && msgTS != "" {
			action.SlackMsgTS = msgTS
			action.SlackChannel = g.slack.ChannelID()
			_ = g.store.UpdateAction(ctx, action)
		}

		approved, by, waitErr := g.approval.Wait(ctx, action.ID)
		if waitErr != nil {
			// Timeout or cancellation.
			g.resolveAction(ctx, action, models.ActionStatusDenied, "", nil, "approval timeout: "+waitErr.Error())
			_ = g.slack.UpdateApprovalMessage(action)
			writeError(w, req.ID, -32603, "approval request timed out")
			return
		}

		if !approved {
			g.resolveAction(ctx, action, models.ActionStatusDenied, by, nil, "denied by "+by)
			_ = g.slack.UpdateApprovalMessage(action)
			writeError(w, req.ID, -32603, "action denied by "+by)
			return
		}

		// Approved — forward to upstream.
		result, fwdErr := g.forwardRaw(ctx, agentID, body)
		if fwdErr != nil {
			g.resolveAction(ctx, action, models.ActionStatusFailed, by, nil, fwdErr.Error())
			_ = g.slack.UpdateApprovalMessage(action)
			writeError(w, req.ID, -32603, "upstream error: "+fwdErr.Error())
			return
		}
		action.ResolvedBy = by
		g.resolveAction(ctx, action, models.ActionStatusCompleted, by, result, "")
		_ = g.slack.UpdateApprovalMessage(action)
		w.Write(result)
	}
}

func (g *Gateway) resolveAction(
	ctx context.Context,
	action *models.Action,
	status models.ActionStatus,
	by string,
	result interface{},
	errMsg string,
) {
	now := time.Now()
	action.Status = status
	action.ResolvedAt = &now
	if by != "" {
		action.ResolvedBy = by
	}
	action.Result = result
	action.Error = errMsg
	_ = g.store.UpdateAction(ctx, action)
}

// forward passes a non-tool-call request to the upstream MCP server transparently.
func (g *Gateway) forward(ctx context.Context, w http.ResponseWriter, agentID string, body []byte, id interface{}) {
	result, err := g.forwardRaw(ctx, agentID, body)
	if err != nil {
		writeError(w, id, -32603, err.Error())
		return
	}
	w.Write(result)
}

func (g *Gateway) forwardRaw(ctx context.Context, agentID string, body []byte) ([]byte, error) {
	agent, err := g.store.GetAgent(ctx, agentID)
	if err != nil || agent.MCPEndpoint == "" {
		return nil, fmt.Errorf("no upstream MCP endpoint configured for agent %s", agentID)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", agent.MCPEndpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("upstream request failed: %w", err)
	}
	defer resp.Body.Close()

	return io.ReadAll(resp.Body)
}

func writeError(w http.ResponseWriter, id interface{}, code int, msg string) {
	resp := models.MCPResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &models.MCPError{Code: code, Message: msg},
	}
	json.NewEncoder(w).Encode(resp)
}

func extractString(m map[string]interface{}, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func reasonFrom(rule *models.PolicyRule) string {
	if rule == nil {
		return "no matching allow rule"
	}
	if rule.Reason != "" {
		return rule.Reason
	}
	return "policy rule: " + string(rule.Decision)
}
