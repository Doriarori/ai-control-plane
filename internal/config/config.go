package config

import (
	"os"
	"strconv"
)

type Config struct {
	// Server
	Port     string
	BaseURL  string

	// Storage
	DBPath string

	// Slack
	SlackBotToken   string
	SlackChannelID  string
	SlackSigningSecret string

	// Approval
	ApprovalTimeoutSeconds int

	// Gateway
	GatewaySecret string // shared secret agents use to authenticate to the gateway
}

func Load() *Config {
	timeoutSec := 300
	if v := os.Getenv("APPROVAL_TIMEOUT_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			timeoutSec = n
		}
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	baseURL := os.Getenv("BASE_URL")
	if baseURL == "" {
		baseURL = "http://localhost:" + port
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "./acp.db"
	}

	return &Config{
		Port:                   port,
		BaseURL:                baseURL,
		DBPath:                 dbPath,
		SlackBotToken:          os.Getenv("SLACK_BOT_TOKEN"),
		SlackChannelID:         os.Getenv("SLACK_CHANNEL_ID"),
		SlackSigningSecret:     os.Getenv("SLACK_SIGNING_SECRET"),
		ApprovalTimeoutSeconds: timeoutSec,
		GatewaySecret:          os.Getenv("GATEWAY_SECRET"),
	}
}
