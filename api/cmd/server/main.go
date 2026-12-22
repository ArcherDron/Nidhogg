package main

import (
	"log"
	"os"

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
		MSVCWineLinker:         os.Getenv("MSVC_WINE_LINKER"),
		CargoPath:              os.Getenv("CARGO_PATH"),
	})
	if err != nil {
		log.Fatalf("initialize server: %v", err)
	}

	port := envOr("PORT", "8080")
	log.Printf("Nidhogg API listening on http://localhost:%s", port)
	if err := server.Router().Run(":" + port); err != nil {
		log.Fatalf("run server: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
