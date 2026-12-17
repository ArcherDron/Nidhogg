package app

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (s *Server) listEnrollmentTokens(c *gin.Context) {
	tokens := []EnrollmentToken{}
	if err := ownerScope(s.db, c, "owner_email").Order("created_at desc").Limit(100).Find(&tokens).Error; err != nil {
		respondError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, tokens)
}

func (s *Server) createEnrollmentToken(c *gin.Context) {
	var p struct {
		ListenerID       string `json:"listenerId" binding:"required"`
		ExpiresInMinutes int    `json:"expiresInMinutes" binding:"required,min=5,max=1440"`
	}
	if err := c.ShouldBindJSON(&p); err != nil {
		respondError(c, problem(400, "listenerId and expiry between 5 and 1440 minutes are required"))
		return
	}
	secret, err := randomToken()
	if err != nil {
		respondError(c, err)
		return
	}
	var token EnrollmentToken
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var listener Listener
		if err := ownerScope(tx, c, "created_by").First(&listener, "id = ?", p.ListenerID).Error; err != nil {
			return err
		}
		if listener.Status != "active" {
			return problem(409, "activate the listener before generating an enrollment token")
		}
		var owner Administrator
		if err := tx.Where("email = ? AND status = ?", listener.CreatedBy, "active").First(&owner).Error; err != nil {
			return problem(409, "listener owner is unavailable")
		}
		token = EnrollmentToken{ID: uuid.NewString(), ListenerID: listener.ID, OwnerEmail: listener.CreatedBy, CreatedBy: currentActor(c), TokenHash: hashToken(secret), ExpiresAt: time.Now().UTC().Add(time.Duration(p.ExpiresInMinutes) * time.Minute)}
		if err := tx.Create(&token).Error; err != nil {
			return err
		}
		return audit(tx, currentActor(c), "enrollment_token.created", token.ID)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(201, gin.H{"enrollment": token, "token": secret})
}

func (s *Server) revokeEnrollmentToken(c *gin.Context) {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var token EnrollmentToken
		if err := ownerScope(tx, c, "owner_email").First(&token, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		now := time.Now().UTC()
		if err := tx.Model(&token).Update("revoked_at", now).Error; err != nil {
			return err
		}
		return audit(tx, currentActor(c), "enrollment_token.revoked", token.ID)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.Status(204)
}

func (s *Server) enrollDevice(c *gin.Context) {
	var p struct {
		Token      string `json:"token" binding:"required"`
		Hostname   string `json:"hostname" binding:"required,max=120"`
		OS         string `json:"os" binding:"required,max=120"`
		AgentBuild string `json:"agentBuild" binding:"required,max=80"`
	}
	if err := c.ShouldBindJSON(&p); err != nil || strings.TrimSpace(p.Hostname) == "" {
		respondError(c, problem(400, "token, hostname, os and agentBuild are required"))
		return
	}
	credential, err := randomToken()
	if err != nil {
		respondError(c, err)
		return
	}
	var client Client
	err = s.db.Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		var token EnrollmentToken
		if err := tx.Where("token_hash = ? AND expires_at > ? AND used_at IS NULL AND revoked_at IS NULL", hashToken(p.Token), now).First(&token).Error; err != nil {
			return problem(401, "enrollment token is invalid or expired")
		}
		var listener Listener
		if err := tx.Where("id = ? AND status = ?", token.ListenerID, "active").First(&listener).Error; err != nil {
			return problem(409, "listener is unavailable")
		}
		var owner Administrator
		if err := tx.Where("email = ? AND status = ?", token.OwnerEmail, "active").First(&owner).Error; err != nil {
			return problem(401, "enrollment owner is unavailable")
		}
		client = Client{ID: uuid.NewString(), Hostname: strings.TrimSpace(p.Hostname), OwnerEmail: token.OwnerEmail, ListenerID: token.ListenerID, TokenHash: hashToken(credential), IPAddress: c.ClientIP(), OS: p.OS, AgentBuild: p.AgentBuild, Status: "online", Risk: "unknown", LastSeen: now}
		if err := tx.Create(&client).Error; err != nil {
			return problem(409, "an agent with this hostname already exists")
		}
		if err := tx.Model(&token).Update("used_at", now).Error; err != nil {
			return err
		}
		return audit(tx, client.ID, "agent.enrolled", token.ID)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(201, gin.H{"client": client, "credential": credential})
}

func (s *Server) requireDevice() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") || len(header) <= 7 {
			c.AbortWithStatusJSON(401, gin.H{"error": "agent credential required"})
			return
		}
		var client Client
		if err := s.db.Where("token_hash = ?", hashToken(strings.TrimPrefix(header, "Bearer "))).First(&client).Error; err != nil {
			c.AbortWithStatusJSON(401, gin.H{"error": "invalid agent credential"})
			return
		}
		var owner Administrator
		if err := s.db.Where("email = ? AND status = ?", client.OwnerEmail, "active").First(&owner).Error; err != nil {
			c.AbortWithStatusJSON(401, gin.H{"error": "agent owner is unavailable"})
			return
		}
		c.Set("device", client)
		c.Next()
	}
}

func (s *Server) deviceHeartbeat(c *gin.Context) {
	var p struct {
		CPU    *int `json:"cpu" binding:"required,min=0,max=100"`
		Memory *int `json:"memory" binding:"required,min=0,max=100"`
	}
	if err := c.ShouldBindJSON(&p); err != nil {
		respondError(c, problem(400, "cpu and memory must be between 0 and 100"))
		return
	}
	client := c.MustGet("device").(Client)
	now := time.Now().UTC()
	client.CPU, client.Memory, client.LastSeen, client.IPAddress = *p.CPU, *p.Memory, now, c.ClientIP()
	client.Status, client.Risk = "online", "low"
	if client.CPU >= 85 || client.Memory >= 85 {
		client.Status, client.Risk = "attention", "elevated"
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Client{}).Where("id = ?", client.ID).Updates(map[string]any{"cpu": client.CPU, "memory": client.Memory, "last_seen": now, "ip_address": client.IPAddress, "status": client.Status, "risk": client.Risk}).Error; err != nil {
			return err
		}
		sample := ClientTelemetry{ClientID: client.ID, CPU: client.CPU, Memory: client.Memory, Status: client.Status, CreatedAt: now}
		if err := tx.Create(&sample).Error; err != nil {
			return err
		}
		return tx.Where("client_id = ? AND created_at < ?", client.ID, now.Add(-7*24*time.Hour)).Delete(&ClientTelemetry{}).Error
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, client)
}

func (s *Server) clientDetails(c *gin.Context) {
	hours := 24
	if raw := c.Query("hours"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 168 {
			respondError(c, problem(400, "hours must be between 1 and 168"))
			return
		}
		hours = n
	}
	var client Client
	samples := []ClientTelemetry{}
	jobs := []CommandJob{}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := ownerScope(tx, c, "owner_email").First(&client, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		if err := tx.Where("client_id = ? AND created_at >= ?", client.ID, time.Now().UTC().Add(-time.Duration(hours)*time.Hour)).Order("created_at desc, id desc").Limit(240).Find(&samples).Error; err != nil {
			return err
		}
		return ownerScope(tx, c, "requested_by").Where("id IN (?)", tx.Model(&CommandExecution{}).Select("job_id").Where("client_id = ?", client.ID)).Order("created_at desc").Limit(20).Find(&jobs).Error
	})
	if err != nil {
		respondError(c, err)
		return
	}
	for i, j := 0, len(samples)-1; i < j; i, j = i+1, j-1 {
		samples[i], samples[j] = samples[j], samples[i]
	}
	c.JSON(http.StatusOK, gin.H{"client": client, "telemetry": samples, "commands": jobs, "sampleLimit": 240})
}
