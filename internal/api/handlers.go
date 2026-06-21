package api

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/acpdev/acp/internal/approval"
	"github.com/acpdev/acp/internal/gateway"
	"github.com/acpdev/acp/internal/models"
	slackclient "github.com/acpdev/acp/internal/slack"
	"github.com/acpdev/acp/internal/store"
)

type Handler struct {
	store    store.Store
	gateway  *gateway.Gateway
	approval *approval.Manager
	slack    *slackclient.Client
}

func NewHandler(st store.Store, gw *gateway.Gateway, am *approval.Manager, sc *slackclient.Client) *Handler {
	return &Handler{store: st, gateway: gw, approval: am, slack: sc}
}

// --- Agents ---

func (h *Handler) ListAgents(w http.ResponseWriter, r *http.Request) {
	agents, err := h.store.ListAgents(r.Context())
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if agents == nil {
		agents = []*models.Agent{}
	}
	jsonOK(w, agents)
}

func (h *Handler) CreateAgent(w http.ResponseWriter, r *http.Request) {
	var a models.Agent
	if !decodeJSON(w, r, &a) {
		return
	}
	a.ID = uuid.New().String()
	now := time.Now()
	a.CreatedAt = now
	a.UpdatedAt = now
	if a.Status == "" {
		a.Status = models.AgentStatusActive
	}
	if err := h.store.CreateAgent(r.Context(), &a); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOK(w, a)
}

func (h *Handler) GetAgent(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	a, err := h.store.GetAgent(r.Context(), id)
	if err != nil {
		jsonError(w, http.StatusNotFound, "agent not found")
		return
	}
	jsonOK(w, a)
}

func (h *Handler) UpdateAgent(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	existing, err := h.store.GetAgent(r.Context(), id)
	if err != nil {
		jsonError(w, http.StatusNotFound, "agent not found")
		return
	}
	if !decodeJSON(w, r, existing) {
		return
	}
	existing.ID = id
	if err := h.store.UpdateAgent(r.Context(), existing); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOK(w, existing)
}

func (h *Handler) DeleteAgent(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	if err := h.store.DeleteAgent(r.Context(), id); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOK(w, map[string]string{"status": "deleted"})
}

func (h *Handler) PauseAgent(w http.ResponseWriter, r *http.Request) {
	h.setAgentStatus(w, r, models.AgentStatusPaused)
}

func (h *Handler) ResumeAgent(w http.ResponseWriter, r *http.Request) {
	h.setAgentStatus(w, r, models.AgentStatusActive)
}

func (h *Handler) setAgentStatus(w http.ResponseWriter, r *http.Request, status models.AgentStatus) {
	id := pathParam(r, "id")
	a, err := h.store.GetAgent(r.Context(), id)
	if err != nil {
		jsonError(w, http.StatusNotFound, "agent not found")
		return
	}
	a.Status = status
	if err := h.store.UpdateAgent(r.Context(), a); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOK(w, a)
}

// --- Policies ---

func (h *Handler) ListPolicies(w http.ResponseWriter, r *http.Request) {
	policies, err := h.store.ListPolicies(r.Context())
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if policies == nil {
		policies = []*models.Policy{}
	}
	jsonOK(w, policies)
}

func (h *Handler) CreatePolicy(w http.ResponseWriter, r *http.Request) {
	var p models.Policy
	if !decodeJSON(w, r, &p) {
		return
	}
	p.ID = uuid.New().String()
	now := time.Now()
	p.CreatedAt = now
	p.UpdatedAt = now
	if err := h.store.CreatePolicy(r.Context(), &p); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOK(w, p)
}

func (h *Handler) GetPolicy(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	p, err := h.store.GetPolicy(r.Context(), id)
	if err != nil {
		jsonError(w, http.StatusNotFound, "policy not found")
		return
	}
	jsonOK(w, p)
}

func (h *Handler) UpdatePolicy(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	existing, err := h.store.GetPolicy(r.Context(), id)
	if err != nil {
		jsonError(w, http.StatusNotFound, "policy not found")
		return
	}
	if !decodeJSON(w, r, existing) {
		return
	}
	existing.ID = id
	if err := h.store.UpdatePolicy(r.Context(), existing); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOK(w, existing)
}

func (h *Handler) DeletePolicy(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	if err := h.store.DeletePolicy(r.Context(), id); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOK(w, map[string]string{"status": "deleted"})
}

// --- Actions ---

func (h *Handler) ListActions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.ActionFilter{
		AgentID: q.Get("agent_id"),
		Status:  q.Get("status"),
		Limit:   200,
	}
	actions, err := h.store.ListActions(r.Context(), f)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if actions == nil {
		actions = []*models.Action{}
	}
	jsonOK(w, actions)
}

func (h *Handler) GetAction(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	a, err := h.store.GetAction(r.Context(), id)
	if err != nil {
		jsonError(w, http.StatusNotFound, "action not found")
		return
	}
	jsonOK(w, a)
}

func (h *Handler) ApproveAction(w http.ResponseWriter, r *http.Request) {
	h.resolveAction(w, r, true)
}

func (h *Handler) DenyAction(w http.ResponseWriter, r *http.Request) {
	h.resolveAction(w, r, false)
}

func (h *Handler) resolveAction(w http.ResponseWriter, r *http.Request, approved bool) {
	id := pathParam(r, "id")

	var body struct {
		By string `json:"by"`
	}
	decodeJSON(w, r, &body) // optional body
	if body.By == "" {
		body.By = r.Header.Get("X-Resolved-By")
	}
	if body.By == "" {
		body.By = "api"
	}

	a, err := h.store.GetAction(r.Context(), id)
	if err != nil {
		jsonError(w, http.StatusNotFound, "action not found")
		return
	}
	if a.Status != models.ActionStatusPending {
		jsonError(w, http.StatusConflict, "action is not pending")
		return
	}

	delivered := h.approval.Resolve(id, approved, body.By)
	if !delivered {
		// Already timed out — update the store directly.
		now := time.Now()
		status := models.ActionStatusDenied
		if approved {
			status = models.ActionStatusApproved
		}
		a.Status = status
		a.ResolvedAt = &now
		a.ResolvedBy = body.By
		_ = h.store.UpdateAction(r.Context(), a)
	}

	// Redirect to dashboard if this is a browser link click (Slack button).
	if r.Header.Get("Accept") == "" || contains(r.Header.Get("Accept"), "text/html") {
		http.Redirect(w, r, "/?action="+id, http.StatusFound)
		return
	}

	action := "approved"
	if !approved {
		action = "denied"
	}
	jsonOK(w, map[string]string{"status": action, "id": id})
}

// --- Gateway ---

func (h *Handler) GatewayProxy(w http.ResponseWriter, r *http.Request) {
	agentID := pathParam(r, "agent_id")
	h.gateway.Handle(w, r, agentID)
}

// --- Stats ---

func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	agents, _ := h.store.ListAgents(ctx)
	pending, _ := h.store.ListActions(ctx, store.ActionFilter{Status: "pending", Limit: 1000})
	recent, _ := h.store.ListActions(ctx, store.ActionFilter{Limit: 1000})

	type stats struct {
		TotalAgents   int `json:"total_agents"`
		ActiveAgents  int `json:"active_agents"`
		PausedAgents  int `json:"paused_agents"`
		PendingApprovals int `json:"pending_approvals"`
		TotalActions  int `json:"total_actions"`
	}

	active := 0
	paused := 0
	for _, a := range agents {
		if a.Status == models.AgentStatusPaused {
			paused++
		} else {
			active++
		}
	}

	jsonOK(w, stats{
		TotalAgents:      len(agents),
		ActiveAgents:     active,
		PausedAgents:     paused,
		PendingApprovals: len(pending),
		TotalActions:     len(recent),
	})
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(s) > 0 && containsStr(s, sub))
}

func containsStr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
