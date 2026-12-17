package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const terminalOutputLimit = 1 << 20

func (s *Server) terminalCapabilities(c *gin.Context) {
	var client Client
	if err := ownerScope(s.db, c, "owner_email").First(&client, "id = ?", c.Param("id")).Error; err != nil {
		respondError(c, err)
		return
	}
	shells := client.TerminalShells
	if shells == nil {
		shells = []string{}
	}
	c.JSON(http.StatusOK, gin.H{"clientId": client.ID, "hostname": client.Hostname, "shells": shells})
}

func (s *Server) reportTerminalCapabilities(c *gin.Context) {
	var payload struct {
		Shells []string `json:"shells" binding:"required"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil || len(payload.Shells) == 0 || len(payload.Shells) > 16 {
		respondError(c, problem(http.StatusBadRequest, "one to sixteen shell names are required"))
		return
	}
	shells := make([]string, 0, len(payload.Shells))
	seen := map[string]bool{}
	for _, shell := range payload.Shells {
		shell = strings.TrimSpace(shell)
		if len(shell) < 1 || len(shell) > 80 || seen[shell] {
			continue
		}
		seen[shell] = true
		shells = append(shells, shell)
	}
	if len(shells) == 0 {
		respondError(c, problem(http.StatusBadRequest, "shell names cannot be empty"))
		return
	}
	device := c.MustGet("device").(Client)
	now := time.Now().UTC()
	encodedShells, err := json.Marshal(shells)
	if err != nil {
		respondError(c, err)
		return
	}
	if err := s.db.Model(&Client{}).Where("id = ?", device.ID).Updates(map[string]any{
		"terminal_shells": string(encodedShells), "last_seen": now, "status": "online", "risk": "low",
	}).Error; err != nil {
		respondError(c, err)
		return
	}
	device.TerminalShells = shells
	device.LastSeen = now
	device.Status, device.Risk = "online", "low"
	_ = s.db.Create(&AuditEvent{Actor: device.ID, Action: "terminal.capabilities.reported", Resource: device.ID}).Error
	c.JSON(http.StatusOK, gin.H{"clientId": device.ID, "shells": shells})
}

func (s *Server) createTerminalSession(c *gin.Context) {
	var payload struct {
		Shell string `json:"shell" binding:"required"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		respondError(c, problem(http.StatusBadRequest, "shell is required"))
		return
	}
	payload.Shell = strings.TrimSpace(payload.Shell)
	var session TerminalSession
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var client Client
		if err := ownerScope(tx, c, "owner_email").First(&client, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		if !containsShell(client.TerminalShells, payload.Shell) {
			return problem(http.StatusConflict, "the agent has not reported this shell")
		}
		session = TerminalSession{
			ID: uuid.NewString(), ClientID: client.ID, OwnerEmail: client.OwnerEmail,
			Shell: payload.Shell, Status: "open", CreatedBy: currentActor(c),
		}
		if err := tx.Create(&session).Error; err != nil {
			return err
		}
		return audit(tx, currentActor(c), "terminal.session.created", session.ID)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, session)
}

func (s *Server) terminalSessionDetails(c *gin.Context) {
	var session TerminalSession
	var commands []TerminalCommand
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := ownerScope(tx, c, "owner_email").First(&session, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		return tx.Where("session_id = ?", session.ID).Order("created_at, id").Find(&commands).Error
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"session": session, "commands": commands})
}

func (s *Server) createTerminalCommand(c *gin.Context) {
	var payload struct {
		Command string `json:"command" binding:"required,max=8192"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil || strings.TrimSpace(payload.Command) == "" {
		respondError(c, problem(http.StatusBadRequest, "command is required and must be at most 8192 characters"))
		return
	}
	var command TerminalCommand
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var session TerminalSession
		if err := ownerScope(tx, c, "owner_email").First(&session, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		if session.Status != "open" {
			return problem(http.StatusConflict, "terminal session is closed")
		}
		command = TerminalCommand{
			ID: uuid.NewString(), SessionID: session.ID, ClientID: session.ClientID,
			Shell: session.Shell, Command: payload.Command, Status: "queued",
			RequestedBy: currentActor(c),
		}
		if err := tx.Create(&command).Error; err != nil {
			return err
		}
		return audit(tx, currentActor(c), "terminal.command.created", command.ID)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, command)
}

func (s *Server) closeTerminalSession(c *gin.Context) {
	var session TerminalSession
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := ownerScope(tx, c, "owner_email").First(&session, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		if session.Status == "closed" {
			return nil
		}
		now := time.Now().UTC()
		session.Status, session.ClosedAt = "closed", &now
		if err := tx.Save(&session).Error; err != nil {
			return err
		}
		if err := tx.Model(&TerminalCommand{}).Where("session_id = ? AND status = ?", session.ID, "queued").Updates(map[string]any{"status": "cancelled", "finished_at": now}).Error; err != nil {
			return err
		}
		if err := tx.Model(&TerminalCommand{}).Where("session_id = ? AND status = ?", session.ID, "running").Updates(map[string]any{"status": "cancelling"}).Error; err != nil {
			return err
		}
		return audit(tx, currentActor(c), "terminal.session.closed", session.ID)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, session)
}

func (s *Server) claimTerminalCommand(c *gin.Context) {
	device := c.MustGet("device").(Client)
	var command TerminalCommand
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var session TerminalSession
		if err := tx.Where("client_id = ? AND status = ?", device.ID, "open").Order("created_at").First(&session).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return nil
			}
			return err
		}
		if err := tx.Where("session_id = ? AND status = ?", session.ID, "queued").Order("created_at, id").First(&command).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return nil
			}
			return err
		}
		now := time.Now().UTC()
		command.Status, command.StartedAt = "running", &now
		return tx.Save(&command).Error
	})
	if err != nil {
		respondError(c, err)
		return
	}
	if command.ID == "" {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, command)
}

func (s *Server) terminalCommandStatus(c *gin.Context) {
	device := c.MustGet("device").(Client)
	var command TerminalCommand
	if err := s.db.Where("id = ? AND client_id = ?", c.Param("id"), device.ID).First(&command).Error; err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"id": command.ID, "status": command.Status, "sequence": command.Sequence,
	})
}

func (s *Server) reportTerminalResult(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	var payload struct {
		Sequence int    `json:"sequence" binding:"required,min=1"`
		Status   string `json:"status" binding:"required,oneof=running completed failed cancelled"`
		Output   string `json:"output"`
		ExitCode *int   `json:"exitCode"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil || len(payload.Output) > terminalOutputLimit {
		respondError(c, problem(http.StatusBadRequest, "provide sequence, status and output of at most 1 MiB"))
		return
	}
	if (payload.Status == "completed" || payload.Status == "failed") && payload.ExitCode == nil {
		respondError(c, problem(http.StatusBadRequest, "terminal results require exitCode"))
		return
	}
	device := c.MustGet("device").(Client)
	var command TerminalCommand
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ? AND client_id = ?", c.Param("id"), device.ID).First(&command).Error; err != nil {
			return err
		}
		if payload.Sequence == command.Sequence && payload.Output == command.Output && payload.Status == command.Status {
			return nil
		}
		if command.Status != "running" && !(command.Status == "cancelling" && payload.Status == "cancelled") {
			return problem(http.StatusConflict, "terminal command is not running")
		}
		if payload.Sequence != command.Sequence+1 {
			return problem(http.StatusConflict, "terminal result sequence is out of order")
		}
		command.Sequence, command.Output, command.Status, command.ExitCode = payload.Sequence, payload.Output, payload.Status, payload.ExitCode
		if payload.Status != "running" {
			now := time.Now().UTC()
			command.FinishedAt = &now
		}
		if err := tx.Save(&command).Error; err != nil {
			return err
		}
		return audit(tx, device.ID, "terminal.command.result", command.ID)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, command)
}

func containsShell(shells []string, wanted string) bool {
	for _, shell := range shells {
		if shell == wanted {
			return true
		}
	}
	return false
}
