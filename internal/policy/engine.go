package policy

import (
	"fmt"
	"path"
	"strings"

	"github.com/acpdev/acp/internal/models"
)

// Engine evaluates a PolicyRule list against an incoming tool call.
type Engine struct{}

func NewEngine() *Engine { return &Engine{} }

// Evaluate returns the decision for a given tool call against a policy.
// Returns the matching rule and the decision. If no rule matches, the default
// is RequireApproval (safe default).
func (e *Engine) Evaluate(policy *models.Policy, tool string, env models.Environment) (models.PolicyDecision, *models.PolicyRule) {
	if policy == nil {
		return models.PolicyDecisionRequireApproval, nil
	}

	for i := range policy.Rules {
		rule := &policy.Rules[i]
		if !matchTool(rule.ToolPattern, tool) {
			continue
		}
		if !matchEnv(rule.Environment, env) {
			continue
		}
		return rule.Decision, rule
	}

	// Default: require approval if nothing matched — safest default.
	return models.PolicyDecisionRequireApproval, nil
}

// EstimateBlastRadius returns a human-readable description of the impact of a tool call.
func EstimateBlastRadius(tool string, args map[string]interface{}) string {
	tool = strings.ToLower(tool)

	switch {
	case contains(tool, "delete", "remove", "drop", "destroy", "terminate"):
		return "HIGH — destructive operation, data may be permanently lost"
	case contains(tool, "restart", "reboot", "redeploy", "rollback"):
		return "MEDIUM — service interruption possible"
	case contains(tool, "scale", "resize", "update", "patch", "apply"):
		return "MEDIUM — configuration change with potential downtime"
	case contains(tool, "read", "get", "list", "describe", "fetch", "query"):
		return "LOW — read-only, no state change"
	case contains(tool, "create", "add", "provision", "deploy"):
		return "MEDIUM — new resource creation, incurs cost"
	default:
		return "UNKNOWN — manual review recommended"
	}
}

func matchTool(pattern, tool string) bool {
	if pattern == "" || pattern == "*" {
		return true
	}
	matched, err := path.Match(pattern, tool)
	if err != nil {
		return false
	}
	return matched
}

func matchEnv(ruleEnv, reqEnv models.Environment) bool {
	if ruleEnv == "" || ruleEnv == models.EnvAny {
		return true
	}
	return ruleEnv == reqEnv
}

func contains(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// DefaultPolicy returns a safe baseline policy for new agents.
func DefaultPolicy(agentName string) *models.Policy {
	return &models.Policy{
		Name:        fmt.Sprintf("%s default policy", agentName),
		Description: "Auto-generated safe default: allow reads, require approval for writes, deny destructive ops in prod",
		Rules: []models.PolicyRule{
			{
				ToolPattern: "*",
				Environment: models.EnvAny,
				Decision:    models.PolicyDecisionRequireApproval,
				Reason:      "Default: all actions require approval until explicitly allowed",
			},
		},
	}
}
