package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
)

const agentBuildTarget = "x86_64-pc-windows-msvc"

var agentBuildSlot = make(chan struct{}, 1)
var cargoBinaryName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var cargoFeatures = regexp.MustCompile(`^[A-Za-z0-9_-]+(?:,[A-Za-z0-9_-]+)*$`)

// Only listener connection settings are supplied, never server TLS private keys.
type agentBuildConfig struct {
	ListenerID string         `json:"listenerId"`
	Protocol   string         `json:"protocol"`
	PublicHost string         `json:"publicHost"`
	Port       int            `json:"port"`
	TLSMode    string         `json:"tlsMode"`
	Parameters map[string]any `json:"parameters"`
}

func (s *Server) buildListenerAgent(c *gin.Context) {
	var listener Listener
	if err := ownerScope(s.db, c, "created_by").First(&listener, "id = ?", c.Param("id")).Error; err != nil {
		respondError(c, err)
		return
	}
	if s.config.AgentSourcePath == "" || s.config.MSVCWineLinker == "" || !cargoBinaryName.MatchString(s.config.AgentBinaryName) ||
		(s.config.AgentBuildFeatures != "" && !cargoFeatures.MatchString(s.config.AgentBuildFeatures)) {
		respondError(c, problem(http.StatusServiceUnavailable, "agent builder is not configured; contact the administrator"))
		return
	}
	select {
	case agentBuildSlot <- struct{}{}:
		defer func() { <-agentBuildSlot }()
	default:
		respondError(c, problem(http.StatusConflict, "another agent build is already running"))
		return
	}
	if err := audit(s.db, currentActor(c), "listener.agent_build_requested", listener.ID); err != nil {
		respondError(c, err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Minute)
	defer cancel()
	file, cleanup, err := s.compileAgent(ctx, listener)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		_ = audit(s.db, currentActor(c), "listener.agent_build_failed", listener.ID)
		log.Printf("agent build failed for listener %s: %v", listener.ID, err)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			respondError(c, problem(http.StatusGatewayTimeout, "agent build timed out"))
		} else {
			respondError(c, problem(http.StatusInternalServerError, "agent build failed; check the server toolchain and agent project"))
		}
		return
	}
	defer file.Close()
	if err := audit(s.db, currentActor(c), "listener.agent_build_completed", listener.ID); err != nil {
		respondError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Content-Disposition", `attachment; filename="`+s.config.AgentBinaryName+`.exe"`)
	c.DataFromReader(http.StatusOK, -1, "application/octet-stream", file, nil)
}

func (s *Server) compileAgent(ctx context.Context, listener Listener) (*os.File, func(), error) {
	dir, err := os.MkdirTemp("", "nidhogg-agent-build-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	config := agentBuildConfig{listener.ID, listener.Protocol, listener.PublicHost, listener.Port, listener.TLSMode, listener.Parameters}
	data, err := json.Marshal(config)
	if err != nil {
		return nil, cleanup, err
	}
	configPath := filepath.Join(dir, "listener.json")
	if err := os.WriteFile(configPath, data, 0600); err != nil {
		return nil, cleanup, err
	}
	cargo := s.config.CargoPath
	if cargo == "" {
		cargo = "cargo"
	}
	sourcePath, err := filepath.Abs(s.config.AgentSourcePath)
	if err != nil {
		return nil, cleanup, err
	}
	manifest := filepath.Join(sourcePath, "Cargo.toml")
	args := []string{"build", "--manifest-path", manifest, "--target", agentBuildTarget, "--bin", s.config.AgentBinaryName}
	if s.config.AgentBuildFeatures != "" {
		args = append(args, "--features", s.config.AgentBuildFeatures)
	}
	cmd := exec.CommandContext(ctx, cargo, args...)
	cmd.Dir = sourcePath
	// Cargo build scripts are trusted code. Do not pass server credentials into them.
	for _, key := range []string{"PATH", "HOME", "CARGO_HOME", "RUSTUP_HOME", "WINEPREFIX", "WINE_EXEC", "LANG", "SSL_CERT_FILE", "SSL_CERT_DIR"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	cmd.Env = append(cmd.Env,
		"CARGO_TARGET_DIR="+filepath.Join(dir, "target"),
		"CARGO_TARGET_X86_64_PC_WINDOWS_MSVC_LINKER="+s.config.MSVCWineLinker,
		"NIDHOGG_LISTENER_CONFIG="+configPath,
	)
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err := cmd.Run(); err != nil {
		return nil, cleanup, fmt.Errorf("cargo build failed: %w", err)
	}
	path := filepath.Join(dir, "target", agentBuildTarget, "debug", s.config.AgentBinaryName+".exe")
	file, err := os.Open(path)
	if err != nil {
		return nil, cleanup, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 100<<20 {
		_ = file.Close()
		return nil, cleanup, fmt.Errorf("invalid build artifact")
	}
	header := make([]byte, 2)
	if _, err := io.ReadFull(file, header); err != nil || string(header) != "MZ" {
		_ = file.Close()
		return nil, cleanup, fmt.Errorf("build artifact is not a Windows executable")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		_ = file.Close()
		return nil, cleanup, err
	}
	return file, cleanup, nil
}
