package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"nidhogg/api/internal/app"
)

func main() {
	databasePath := envOr("DATABASE_PATH", "nidhogg.db")
	server, err := app.NewServer(app.Config{
		DatabasePath:           databasePath,
		AIBaseURL:              os.Getenv("AI_BASE_URL"),
		AIAPIKey:               os.Getenv("AI_API_KEY"),
		AIModel:                envOr("AI_MODEL", "nidhogg-operator"),
		AllowedOrigin:          envOr("ALLOWED_ORIGIN", "http://localhost:3000"),
		CertificateStoragePath: envOr("CERTIFICATE_STORAGE_PATH", "/data/listener-certs"),
		SMTPAddress:            os.Getenv("SMTP_ADDRESS"),
		SMTPUsername:           os.Getenv("SMTP_USERNAME"),
		SMTPPassword:           os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:               os.Getenv("SMTP_FROM"),
		AgentSourcePath:        os.Getenv("AGENT_SOURCE_PATH"),
		AgentBinaryName:        os.Getenv("AGENT_BINARY_NAME"),
		AgentBuildFeatures:     os.Getenv("AGENT_BUILD_FEATURES"),
		MSVCWineLinker:         os.Getenv("MSVC_WINE_LINKER"),
		CargoPath:              os.Getenv("CARGO_PATH"),
		EnableListenerServers:  true,
	})
	if err != nil {
		log.Fatalf("initialize server: %v", err)
	}

	port := envOr("PORT", "8080")
	log.Printf("Nidhogg API listening on http://localhost:%s", port)
	api := &http.Server{Addr: ":" + port, Handler: server.Router(), ReadHeaderTimeout: 10 * time.Second}
	signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-signals.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = api.Shutdown(ctx)
		_ = server.Shutdown(ctx)
	}()
	if err := api.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("run API server: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
