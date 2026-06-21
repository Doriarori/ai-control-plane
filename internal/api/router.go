package api

import (
	"net/http"
)

// NewRouter wires up all API routes and the gateway proxy endpoint.
func NewRouter(h *Handler, staticFS http.FileSystem) http.Handler {
	mux := http.NewServeMux()

	// --- Agents ---
	mux.HandleFunc("GET /api/agents", h.ListAgents)
	mux.HandleFunc("POST /api/agents", h.CreateAgent)
	mux.HandleFunc("GET /api/agents/{id}", h.GetAgent)
	mux.HandleFunc("PUT /api/agents/{id}", h.UpdateAgent)
	mux.HandleFunc("DELETE /api/agents/{id}", h.DeleteAgent)
	mux.HandleFunc("POST /api/agents/{id}/pause", h.PauseAgent)
	mux.HandleFunc("POST /api/agents/{id}/resume", h.ResumeAgent)

	// --- Policies ---
	mux.HandleFunc("GET /api/policies", h.ListPolicies)
	mux.HandleFunc("POST /api/policies", h.CreatePolicy)
	mux.HandleFunc("GET /api/policies/{id}", h.GetPolicy)
	mux.HandleFunc("PUT /api/policies/{id}", h.UpdatePolicy)
	mux.HandleFunc("DELETE /api/policies/{id}", h.DeletePolicy)

	// --- Actions ---
	mux.HandleFunc("GET /api/actions", h.ListActions)
	mux.HandleFunc("GET /api/actions/{id}", h.GetAction)
	mux.HandleFunc("POST /api/actions/{id}/approve", h.ApproveAction)
	mux.HandleFunc("GET /api/actions/{id}/approve", h.ApproveAction) // Slack button link clicks use GET
	mux.HandleFunc("POST /api/actions/{id}/deny", h.DenyAction)
	mux.HandleFunc("GET /api/actions/{id}/deny", h.DenyAction)

	// --- Stats ---
	mux.HandleFunc("GET /api/stats", h.Stats)

	// --- MCP Gateway ---
	// Agents point their MCP client to: POST /gateway/{agent_id}
	mux.HandleFunc("POST /gateway/{agent_id}", h.GatewayProxy)

	// --- Static UI ---
	mux.Handle("/", http.FileServer(staticFS))

	return corsMiddleware(loggingMiddleware(mux))
}
