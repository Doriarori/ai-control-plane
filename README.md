# AI Control Plane

A governance and enforcement layer for autonomous operational agents. Sits between your AI agents and the systems they act on — every tool call passes through a policy check before it executes.

```
Agent  →  POST /gateway/{agent_id}  →  ACP  →  Policy check  →  upstream MCP server
                                          ↓
                                    require_approval?
                                          ↓
                                    Slack notification → human decision → resume or reject
```

## The problem it solves

Observability tools like LangSmith or Langfuse are built for the people who **build** agents. ACP is built for the people who **run** them: platform engineers who've connected 2–3 third-party ops agents (AWS DevOps Agent, Kubiya, Wild Moose) and now need a single place to see what they're doing, enforce who can do what, and stop anything before it touches production.

The key gap: no existing tool understands agent semantics — intent, blast radius, per-environment scope, approval workflows. IAM alone doesn't give you "restart pods in staging automatically, but always ask before touching prod."

## Architecture

```
┌──────────────────────────────────────────────────────────────┐
│                      AI Control Plane                        │
│                                                              │
│  ┌─────────────┐   ┌──────────────┐   ┌──────────────────┐ │
│  │ MCP Gateway │   │ Policy Engine│   │ Approval Manager │ │
│  │  /gateway/  │──▶│  (glob rules)│──▶│  (Slack + hold)  │ │
│  └─────────────┘   └──────────────┘   └──────────────────┘ │
│         │                                        │           │
│  ┌──────▼──────────────────────────────────────▼────────┐  │
│  │                    SQLite Store                       │  │
│  │   agents · policies · actions (immutable audit log)  │  │
│  └───────────────────────────────────────────────────────┘  │
│                                                              │
│  ┌──────────────────────┐   ┌─────────────────────────────┐ │
│  │  REST API  /api/     │   │  Control Plane UI  /        │ │
│  └──────────────────────┘   └─────────────────────────────┘ │
└──────────────────────────────────────────────────────────────┘
```

**MCP Gateway** — HTTP reverse proxy for MCP JSON-RPC. Intercepts `tools/call`, evaluates the agent's policy, then either: forwards immediately (allow), holds and sends a Slack approval request (require_approval), or rejects outright (deny).

**Policy Engine** — glob-based rule matching. Rules are evaluated in order; first match wins. Default decision when no rule matches: `require_approval` (safe default).

**Approval Manager** — in-memory channel per pending action. The gateway goroutine blocks on the channel; the API handler or Slack button delivers the decision. Configurable timeout (default 5 min).

**Audit Log** — every action is written to SQLite before it executes: tool name, arguments, blast radius estimate, decision, who resolved it, result. Immutable from the agent's perspective.

## Getting started

**Prerequisites:** Go 1.21+ (no CGO required — uses pure-Go SQLite).

```bash
git clone <repo>
cd ai_control_plane

cp .env.example .env        # edit as needed
go run ./cmd/acp            # → http://localhost:8080
```

### With Docker

```bash
docker compose up
```

### With Slack approvals

Set in `.env`:

```
SLACK_BOT_TOKEN=xoxb-...
SLACK_CHANNEL_ID=C0123456789
```

The bot needs `chat:write` scope. Approval decisions can come from the Slack buttons or directly from the API.

## Connecting an agent

Point the agent's MCP client at ACP instead of the real MCP server:

```
# Before
MCP_ENDPOINT=http://my-mcp-server:9000

# After
MCP_ENDPOINT=http://localhost:8080/gateway/<agent_id>
```

ACP proxies all non-`tools/call` traffic (tool listing, etc.) transparently. Only tool invocations are intercepted.

### Register an agent

```bash
# 1. Create a policy
curl -X POST http://localhost:8080/api/policies \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "prod-strict",
    "description": "Read-only auto-approved, writes require approval, destructive ops blocked",
    "rules": [
      { "tool_pattern": "list_*",   "environment": "*",    "decision": "allow"            },
      { "tool_pattern": "get_*",    "environment": "*",    "decision": "allow"            },
      { "tool_pattern": "delete_*", "environment": "prod", "decision": "deny",
        "reason": "Destructive ops blocked in prod"                                        },
      { "tool_pattern": "*",        "environment": "*",    "decision": "require_approval" }
    ]
  }'

# 2. Register the agent (use the policy ID from step 1)
curl -X POST http://localhost:8080/api/agents \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "aws-devops-agent",
    "description": "AWS infrastructure automation",
    "mcp_endpoint": "http://my-mcp-server:9000",
    "policy_id": "<policy_id>"
  }'

# 3. Point the agent at ACP
# MCP_ENDPOINT=http://localhost:8080/gateway/<agent_id>
```

## Policy rules

Rules are evaluated top-to-bottom; the first match wins.

| Field | Type | Description |
|---|---|---|
| `tool_pattern` | glob string | Matched against the tool name. `*` matches anything. Examples: `list_*`, `delete_*`, `restart_pod` |
| `environment` | `staging` / `prod` / `*` | Restricts the rule to an environment. `*` matches all. |
| `decision` | `allow` / `require_approval` / `deny` | What to do when this rule matches. |
| `reason` | string | Optional. Shown in Slack and audit log. |

**Blast radius** is estimated automatically from the tool name (keyword matching for destructive/read/write operations) and shown in the Slack approval card and audit log.

## API reference

### Agents

| Method | Path | Description |
|---|---|---|
| `GET` | `/api/agents` | List all agents |
| `POST` | `/api/agents` | Register a new agent |
| `GET` | `/api/agents/:id` | Get agent detail |
| `PUT` | `/api/agents/:id` | Update agent |
| `DELETE` | `/api/agents/:id` | Remove agent |
| `POST` | `/api/agents/:id/pause` | Kill-switch: pause all new actions |
| `POST` | `/api/agents/:id/resume` | Resume a paused agent |

### Policies

| Method | Path | Description |
|---|---|---|
| `GET` | `/api/policies` | List policies |
| `POST` | `/api/policies` | Create policy |
| `GET` | `/api/policies/:id` | Get policy |
| `PUT` | `/api/policies/:id` | Update policy |
| `DELETE` | `/api/policies/:id` | Delete policy |

### Actions (audit log)

| Method | Path | Description |
|---|---|---|
| `GET` | `/api/actions` | List actions. Query: `agent_id`, `status`, `limit` |
| `GET` | `/api/actions/:id` | Get action detail |
| `POST` | `/api/actions/:id/approve` | Approve a pending action |
| `POST` | `/api/actions/:id/deny` | Deny a pending action |

Both approve/deny also accept `GET` (for Slack button links). Optional body: `{ "by": "@username" }`.

### MCP Gateway

| Method | Path | Description |
|---|---|---|
| `POST` | `/gateway/:agent_id` | MCP JSON-RPC endpoint for agents |

### Stats

| Method | Path | Description |
|---|---|---|
| `GET` | `/api/stats` | Agent counts, pending approvals, action totals |

## Configuration

All configuration via environment variables:

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8080` | HTTP listen port |
| `BASE_URL` | `http://localhost:8080` | Public URL (used in Slack button links) |
| `DB_PATH` | `./acp.db` | SQLite database path |
| `SLACK_BOT_TOKEN` | — | Slack bot token (`xoxb-...`) |
| `SLACK_CHANNEL_ID` | — | Channel to post approval requests |
| `SLACK_SIGNING_SECRET` | — | For verifying Slack webhook signatures |
| `APPROVAL_TIMEOUT_SECONDS` | `300` | How long to wait before auto-denying |
| `GATEWAY_SECRET` | — | Shared secret agents include in `X-ACP-Secret` |

## Positioning

| Tool | Who it's for | What it does |
|---|---|---|
| LangSmith / Langfuse / Arize | Agent **developers** | Build-time observability, prompt regression, cost tracking |
| **AI Control Plane** | Platform / DevOps **operators** | Runtime governance and enforcement over deployed agents |
| Palo Alto AgentiX | Security teams | Threat detection, SOC integration |

ACP is complementary to observability tools — it ingests the same OpenTelemetry traces, adds the enforcement layer on top.

## Roadmap

- [ ] Credential broker — agents request scoped short-lived IAM credentials through ACP instead of holding long-lived keys directly
- [ ] Policy-as-code — sync policies from YAML files in a git repo via webhook
- [ ] Behavioral drift detection — alert when an agent's action pattern deviates from its baseline
- [ ] OpenTelemetry ingest — accept OTel traces from LangSmith/Langfuse, correlate with actions
- [ ] Helm chart for self-hosted Kubernetes deployment
- [ ] Managed cloud offering with SSO, RBAC, compliance reports

## License

Apache 2.0
