package slack

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/acpdev/acp/internal/models"
)

// Client sends approval request messages to Slack via the Bot Token API.
type Client struct {
	token     string
	channelID string
	baseURL   string // ACP base URL for approve/deny callback buttons
	enabled   bool
}

func NewClient(token, channelID, baseURL string) *Client {
	return &Client{
		token:     token,
		channelID: channelID,
		baseURL:   strings.TrimRight(baseURL, "/"),
		enabled:   token != "" && channelID != "",
	}
}

func (c *Client) Enabled() bool   { return c.enabled }
func (c *Client) ChannelID() string { return c.channelID }

// SendApprovalRequest posts an approval request message and returns the message timestamp.
func (c *Client) SendApprovalRequest(action *models.Action) (msgTS string, err error) {
	if !c.enabled {
		return "", nil
	}

	argsJSON, _ := json.MarshalIndent(action.Arguments, "", "  ")
	decisionEmoji := "🟡"
	if action.Decision == models.PolicyDecisionDeny {
		decisionEmoji = "🔴"
	}

	blastEmoji := "⚪"
	switch {
	case strings.Contains(action.BlastRadius, "HIGH"):
		blastEmoji = "🔴"
	case strings.Contains(action.BlastRadius, "MEDIUM"):
		blastEmoji = "🟠"
	case strings.Contains(action.BlastRadius, "LOW"):
		blastEmoji = "🟢"
	}

	approveURL := fmt.Sprintf("%s/api/actions/%s/approve", c.baseURL, action.ID)
	denyURL := fmt.Sprintf("%s/api/actions/%s/deny", c.baseURL, action.ID)

	payload := map[string]interface{}{
		"channel": c.channelID,
		"text":    fmt.Sprintf("Agent `%s` wants to call `%s`", action.AgentName, action.Tool),
		"blocks": []map[string]interface{}{
			{
				"type": "header",
				"text": map[string]interface{}{
					"type": "plain_text",
					"text": fmt.Sprintf("%s Agent Action Approval Required", decisionEmoji),
				},
			},
			{
				"type": "section",
				"fields": []map[string]interface{}{
					{"type": "mrkdwn", "text": fmt.Sprintf("*Agent:*\n`%s`", action.AgentName)},
					{"type": "mrkdwn", "text": fmt.Sprintf("*Tool:*\n`%s`", action.Tool)},
					{"type": "mrkdwn", "text": fmt.Sprintf("*Action ID:*\n`%s`", action.ID)},
					{"type": "mrkdwn", "text": fmt.Sprintf("*Blast Radius:*\n%s %s", blastEmoji, action.BlastRadius)},
				},
			},
			{
				"type": "section",
				"text": map[string]interface{}{
					"type": "mrkdwn",
					"text": fmt.Sprintf("*Arguments:*\n```%s```", string(argsJSON)),
				},
			},
			{
				"type": "actions",
				"elements": []map[string]interface{}{
					{
						"type": "button",
						"text": map[string]interface{}{"type": "plain_text", "text": "✅ Approve"},
						"style": "primary",
						"url":   approveURL,
					},
					{
						"type": "button",
						"text": map[string]interface{}{"type": "plain_text", "text": "❌ Deny"},
						"style": "danger",
						"url":   denyURL,
					},
				},
			},
			{
				"type": "context",
				"elements": []map[string]interface{}{
					{
						"type": "mrkdwn",
						"text": fmt.Sprintf("AI Control Plane • <http://localhost:8080|View Dashboard>"),
					},
				},
			},
		},
	}

	body, _ := json.Marshal(payload)
	req, err := http.NewRequest("POST", "https://slack.com/api/chat.postMessage", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("slack post: %w", err)
	}
	defer resp.Body.Close()

	var result struct {
		OK  bool   `json:"ok"`
		TS  string `json:"ts"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	if !result.OK {
		return "", fmt.Errorf("slack API error: %s", result.Error)
	}
	return result.TS, nil
}

// UpdateApprovalMessage updates the Slack message after a decision is made.
func (c *Client) UpdateApprovalMessage(action *models.Action) error {
	if !c.enabled || action.SlackMsgTS == "" {
		return nil
	}

	statusText := "✅ Approved"
	if action.Status == models.ActionStatusDenied {
		statusText = "❌ Denied"
	}

	by := action.ResolvedBy
	if by == "" {
		by = "system (timeout)"
	}

	payload := map[string]interface{}{
		"channel": action.SlackChannel,
		"ts":      action.SlackMsgTS,
		"text":    fmt.Sprintf("%s by %s", statusText, by),
		"blocks": []map[string]interface{}{
			{
				"type": "section",
				"text": map[string]interface{}{
					"type": "mrkdwn",
					"text": fmt.Sprintf("%s *`%s` on agent `%s`* — resolved by *%s*",
						statusText, action.Tool, action.AgentName, by),
				},
			},
		},
	}

	body, _ := json.Marshal(payload)
	req, err := http.NewRequest("POST", "https://slack.com/api/chat.update", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}
