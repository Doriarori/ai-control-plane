package main

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	acp "github.com/acpdev/acp"
	"github.com/acpdev/acp/internal/api"
	"github.com/acpdev/acp/internal/approval"
	"github.com/acpdev/acp/internal/config"
	"github.com/acpdev/acp/internal/gateway"
	"github.com/acpdev/acp/internal/policy"
	slackclient "github.com/acpdev/acp/internal/slack"
	"github.com/acpdev/acp/internal/store"
)

func main() {
	cfg := config.Load()

	st, err := store.NewSQLiteStore(cfg.DBPath)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	defer st.Close()

	pe := policy.NewEngine()
	am := approval.NewManager(cfg.ApprovalTimeoutSeconds)
	sc := slackclient.NewClient(cfg.SlackBotToken, cfg.SlackChannelID, cfg.BaseURL)

	if sc.Enabled() {
		log.Printf("slack: enabled on channel %s", cfg.SlackChannelID)
	} else {
		log.Println("slack: not configured — set SLACK_BOT_TOKEN + SLACK_CHANNEL_ID to enable")
	}

	gw := gateway.NewGateway(st, pe, am, sc)
	h := api.NewHandler(st, gw, am, sc)

	webContent, err := fs.Sub(acp.WebFS, "web")
	if err != nil {
		log.Fatalf("embed: %v", err)
	}

	router := api.NewRouter(h, http.FS(webContent))

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 10 * time.Minute, // long for approval hold
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		fmt.Printf("\n  AI Control Plane\n  ────────────────\n  http://localhost:%s\n\n", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
