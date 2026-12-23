package app

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type apiProblem struct {
	status  int
	message string
}

func (e apiProblem) Error() string             { return e.message }
func problem(status int, message string) error { return apiProblem{status, message} }
func respondError(c *gin.Context, err error) {
	var p apiProblem
	if errors.As(err, &p) {
		c.JSON(p.status, gin.H{"error": p.message})
	} else if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "resource not found"})
	} else {
		respondDatabaseError(c, err)
	}
}
func ownerScope(db *gorm.DB, c *gin.Context, column string) *gorm.DB {
	if currentUser(c).Role != RoleSuperuser {
		return db.Where(column+" = ?", currentActor(c))
	}
	return db
}
func audit(db *gorm.DB, actor, action, resource string) error {
	return db.Create(&AuditEvent{Actor: actor, Action: action, Resource: resource}).Error
}

type listenerInput struct {
	Name        string         `json:"name"`
	Protocol    string         `json:"protocol"`
	BindAddress string         `json:"bindAddress"`
	Port        int            `json:"port"`
	PublicHost  string         `json:"publicHost"`
	TLSMode     string         `json:"tlsMode"`
	Parameters  map[string]any `json:"parameters"`
}

func (p *listenerInput) validate() error {
	p.Name = strings.TrimSpace(p.Name)
	p.BindAddress = strings.TrimSpace(p.BindAddress)
	p.PublicHost = strings.TrimSpace(p.PublicHost)
	if len(p.Name) < 2 || len(p.Name) > 80 {
		return problem(400, "listener name must be between 2 and 80 characters")
	}
	if p.Protocol != "https" && p.Protocol != "wss" && p.Protocol != "quic" {
		return problem(400, "unsupported protocol")
	}
	if p.Port < 1 || p.Port > 65535 {
		return problem(400, "port must be between 1 and 65535")
	}
	if p.BindAddress == "" {
		p.BindAddress = "0.0.0.0"
	}
	if p.TLSMode == "" {
		p.TLSMode = "automatic"
	}
	if p.TLSMode != "automatic" && p.TLSMode != "provided" && p.TLSMode != "external" {
		return problem(400, "unsupported TLS mode")
	}
	if len(p.Parameters) > 24 {
		return problem(400, "a listener can have at most 24 custom parameters")
	}
	if p.Parameters == nil {
		p.Parameters = map[string]any{}
	}
	return nil
}

func (s *Server) listenerDetails(c *gin.Context) {
	var listener Listener
	if err := ownerScope(s.db, c, "created_by").First(&listener, "id = ?", c.Param("id")).Error; err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, listener)
}

func (s *Server) updateListener(c *gin.Context) {
	var p listenerInput
	if err := c.ShouldBindJSON(&p); err != nil {
		respondError(c, problem(400, "invalid listener configuration"))
		return
	}
	if err := p.validate(); err != nil {
		respondError(c, err)
		return
	}
	var listener Listener
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := ownerScope(tx, c, "created_by").First(&listener, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		if listener.Status == "active" {
			return problem(409, "disable the listener before editing its configuration")
		}
		listener.Name, listener.Protocol, listener.BindAddress, listener.Port = p.Name, p.Protocol, p.BindAddress, p.Port
		listener.PublicHost, listener.TLSMode, listener.Parameters = p.PublicHost, p.TLSMode, p.Parameters
		listener.CertificateStatus = "not_required"
		if p.TLSMode == "external" {
			listener.CertificateStatus = "missing"
			if listener.CertificateStoragePath != "" && listener.PrivateKeyStoragePath != "" {
				listener.CertificateStatus = "uploaded"
			}
		}
		if err := tx.Save(&listener).Error; err != nil {
			return err
		}
		return audit(tx, currentActor(c), "listener.updated", listener.ID)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, listener)
}

func (s *Server) activateListener(c *gin.Context) { s.transitionListener(c, "active") }
func (s *Server) disableListener(c *gin.Context)  { s.transitionListener(c, "disabled") }
func (s *Server) transitionListener(c *gin.Context, status string) {
	var listener Listener
	startedRuntime := false
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := ownerScope(tx, c, "created_by").First(&listener, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		if status == "active" && listener.TLSMode == "external" && listener.CertificateStatus != "uploaded" {
			return problem(409, "upload the external certificate and private key before activation")
		}
		if status == "active" && s.config.EnableListenerServers {
			if err := s.listeners.Start(listenerRuntimeConfig(listener), s.listenerHandler(listener), s.communicationQUIC(listener.ID)); err != nil {
				return problem(http.StatusConflict, err.Error())
			}
			startedRuntime = true
			if listener.TLSMode == "automatic" {
				listener.CertificateStatus = "generated"
			}
		}
		listener.Status = status
		if err := tx.Save(&listener).Error; err != nil {
			return err
		}
		return audit(tx, currentActor(c), "listener."+status, listener.ID)
	})
	if err != nil {
		if startedRuntime {
			_ = s.listeners.Stop(listener.ID)
		}
		respondError(c, err)
		return
	}
	if status != "active" && s.config.EnableListenerServers {
		if err := s.listeners.Stop(listener.ID); err != nil {
			respondError(c, fmt.Errorf("stop listener server: %w", err))
			return
		}
	}
	c.JSON(200, listener)
}

func (s *Server) deleteListener(c *gin.Context) {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var listener Listener
		if err := ownerScope(tx, c, "created_by").First(&listener, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		if listener.Status == "active" {
			return problem(409, "disable the listener before deleting it")
		}
		var clients int64
		if err := tx.Model(&Client{}).Where("listener_id = ?", listener.ID).Count(&clients).Error; err != nil {
			return err
		}
		if clients > 0 {
			return problem(409, "this listener has enrolled agents; disable it to suspend access")
		}
		if err := tx.Where("listener_id = ?", listener.ID).Delete(&EnrollmentToken{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&listener).Error; err != nil {
			return err
		}
		return audit(tx, currentActor(c), "listener.deleted", listener.ID)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.Status(204)
}
