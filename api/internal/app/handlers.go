package app

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"mime/multipart"
)

func (s *Server) dashboard(c *gin.Context) {
	var clients []Client
	var openCommands int64
	clientQuery := s.db
	commandQuery := s.db.Model(&CommandJob{}).Where("status IN ?", []string{"queued", "awaiting approval", "running", "cancelling"})
	if currentUser(c).Role != RoleSuperuser {
		clientQuery = clientQuery.Where("owner_email = ?", currentActor(c))
		commandQuery = commandQuery.Where("requested_by = ?", currentActor(c))
	}
	if err := clientQuery.Find(&clients).Error; err != nil {
		respondDatabaseError(c, err)
		return
	}
	if err := commandQuery.Count(&openCommands).Error; err != nil {
		respondDatabaseError(c, err)
		return
	}

	online := 0
	attention := 0
	for _, client := range clients {
		if client.Status == "online" {
			online++
		}
		if client.Risk == "elevated" || client.Status == "attention" {
			attention++
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"endpoints":    gin.H{"total": len(clients), "online": online, "attention": attention},
		"openCommands": openCommands,
		"threatLevel":  "Active",
		"telemetry": []gin.H{
			{"label": "00:00", "healthy": 68, "signals": 8},
			{"label": "04:00", "healthy": 72, "signals": 11},
			{"label": "08:00", "healthy": 64, "signals": 19},
			{"label": "12:00", "healthy": 78, "signals": 14},
			{"label": "16:00", "healthy": 84, "signals": 9},
			{"label": "20:00", "healthy": 80, "signals": 12},
		},
		"updatedAt": time.Now().UTC(),
	})
}

func (s *Server) listClients(c *gin.Context) {
	var clients []Client
	query := s.db.Order("CASE status WHEN 'attention' THEN 0 WHEN 'online' THEN 1 ELSE 2 END, hostname")
	if currentUser(c).Role != RoleSuperuser {
		query = query.Where("owner_email = ?", currentActor(c))
	}
	if err := query.Find(&clients).Error; err != nil {
		respondDatabaseError(c, err)
		return
	}
	c.JSON(http.StatusOK, clients)
}

func (s *Server) listSkills(c *gin.Context) {
	var skills []Skill
	if err := s.db.Order("id").Find(&skills).Error; err != nil {
		respondDatabaseError(c, err)
		return
	}
	c.JSON(http.StatusOK, skills)
}

func (s *Server) updateSkill(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid skill id"})
		return
	}
	var payload struct {
		Enabled *bool `json:"enabled" binding:"required"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "enabled must be provided"})
		return
	}

	var skill Skill
	if err := s.db.First(&skill, uint(id)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "skill not found"})
		return
	}
	if err := s.db.Model(&skill).Update("enabled", *payload.Enabled).Error; err != nil {
		respondDatabaseError(c, err)
		return
	}
	s.db.Create(&AuditEvent{Actor: currentActor(c), Action: "skill.updated", Resource: skill.Name})
	c.JSON(http.StatusOK, skill)
}

func (s *Server) listAdministrators(c *gin.Context) {
	var administrators []Administrator
	if err := s.db.Order("CASE role WHEN 'Superuser' THEN 0 ELSE 1 END, name").Find(&administrators).Error; err != nil {
		respondDatabaseError(c, err)
		return
	}
	c.JSON(http.StatusOK, administrators)
}

func (s *Server) createAdministrator(c *gin.Context) {
	var payload struct {
		Name     string `json:"name" binding:"required"`
		Email    string `json:"email" binding:"required,email"`
		Password string `json:"password"`
		Role     string `json:"role" binding:"required"`
		Status   string `json:"status"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name, valid email, password and role are required"})
		return
	}
	allowedRoles := map[string]bool{RoleSuperuser: true, RoleNormalUser: true}
	if !allowedRoles[payload.Role] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported administrator role"})
		return
	}
	if payload.Status == "" {
		payload.Status = "active"
	}
	if payload.Status != "active" && payload.Status != "invited" {
		respondError(c, problem(400, "status must be active or invited"))
		return
	}
	passwordHash := ""
	if payload.Status == "active" {
		if len(payload.Password) < 8 || len(payload.Password) > 72 {
			respondError(c, problem(400, "password must be between 8 and 72 bytes"))
			return
		}
		var err error
		passwordHash, err = hashPassword(payload.Password)
		if err != nil {
			respondError(c, err)
			return
		}
	}
	if strings.TrimSpace(payload.Name) == "" {
		respondError(c, problem(400, "name is required"))
		return
	}

	administrator := Administrator{
		Name: strings.TrimSpace(payload.Name), Email: strings.ToLower(strings.TrimSpace(payload.Email)),
		PasswordHash: passwordHash, Role: payload.Role, Status: payload.Status,
	}
	if err := s.db.Create(&administrator).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "an administrator with this email already exists"})
		return
	}
	s.db.Create(&AuditEvent{Actor: currentActor(c), Action: "administrator.created", Resource: administrator.Email})
	c.JSON(http.StatusCreated, administrator)
}

func (s *Server) listCommands(c *gin.Context) {
	var commands []CommandJob
	query := s.db.Order("created_at desc").Limit(20)
	if currentUser(c).Role != RoleSuperuser {
		query = query.Where("requested_by = ?", currentActor(c))
	}
	if err := query.Find(&commands).Error; err != nil {
		respondDatabaseError(c, err)
		return
	}
	c.JSON(http.StatusOK, commands)
}

func (s *Server) createCommand(c *gin.Context) {
	var payload struct {
		Command  string `json:"command" binding:"required"`
		Scope    string `json:"scope" binding:"required,oneof=client all"`
		TargetID string `json:"targetId"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "command and a valid scope are required"})
		return
	}
	if payload.Scope == "all" && currentUser(c).Role != RoleSuperuser {
		c.JSON(http.StatusForbidden, gin.H{"error": "wide-scope commands require superuser access"})
		return
	}
	payload.Command = strings.TrimSpace(payload.Command)
	if len(payload.Command) < 3 || len(payload.Command) > 4000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "command must be between 3 and 4000 characters"})
		return
	}

	job := CommandJob{
		ID: uuid.NewString(), Command: payload.Command, Scope: payload.Scope, TargetID: payload.TargetID,
		Status: "queued", RequestedBy: currentActor(c),
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var clients []Client
		if payload.Scope == "client" {
			var client Client
			if err := ownerScope(tx, c, "owner_email").First(&client, "id = ?", payload.TargetID).Error; err != nil {
				return err
			}
			if client.Status == "offline" {
				return problem(409, "target agent is offline")
			}
			clients = append(clients, client)
		} else {
			if err := tx.Where("status != ?", "offline").Find(&clients).Error; err != nil {
				return err
			}
			job.Status, job.TargetID = "awaiting approval", ""
		}
		if len(clients) == 0 {
			return problem(409, "no active agents are available")
		}
		job.TargetCount = len(clients)
		return createExecutions(tx, &job, clients)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, job)
}

func (s *Server) listListeners(c *gin.Context) {
	var listeners []Listener
	query := s.db.Order("created_at desc")
	if currentUser(c).Role != RoleSuperuser {
		query = query.Where("created_by = ?", currentActor(c))
	}
	if err := query.Find(&listeners).Error; err != nil {
		respondDatabaseError(c, err)
		return
	}
	for index := range listeners {
		if listeners[index].CertificateStatus == "" {
			listeners[index].CertificateStatus = map[bool]string{true: "missing", false: "not_required"}[listeners[index].TLSMode == "external"]
		}
	}
	c.JSON(http.StatusOK, listeners)
}

func (s *Server) createListener(c *gin.Context) {
	var payload struct {
		Name        string         `json:"name" binding:"required"`
		Protocol    string         `json:"protocol" binding:"required,oneof=https wss quic"`
		BindAddress string         `json:"bindAddress"`
		Port        int            `json:"port" binding:"required"`
		PublicHost  string         `json:"publicHost"`
		TLSMode     string         `json:"tlsMode"`
		Parameters  map[string]any `json:"parameters"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name, protocol and a valid port are required"})
		return
	}

	payload.Name = strings.TrimSpace(payload.Name)
	payload.BindAddress = strings.TrimSpace(payload.BindAddress)
	payload.PublicHost = strings.TrimSpace(payload.PublicHost)
	payload.TLSMode = strings.TrimSpace(payload.TLSMode)
	if len(payload.Name) < 2 || len(payload.Name) > 80 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "listener name must be between 2 and 80 characters"})
		return
	}
	if payload.Port < 1 || payload.Port > 65535 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "port must be between 1 and 65535"})
		return
	}
	if payload.BindAddress == "" {
		payload.BindAddress = "0.0.0.0"
	}
	if payload.TLSMode == "" {
		payload.TLSMode = "automatic"
	}
	if payload.TLSMode != "automatic" && payload.TLSMode != "provided" && payload.TLSMode != "external" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported TLS mode"})
		return
	}
	if len(payload.Parameters) > 24 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "a listener can have at most 24 custom parameters"})
		return
	}
	if payload.Parameters == nil {
		payload.Parameters = map[string]any{}
	}

	certificateStatus := "not_required"
	if payload.TLSMode == "external" {
		certificateStatus = "missing"
	}
	listener := Listener{
		ID: uuid.NewString(), Name: payload.Name, Protocol: payload.Protocol, Status: "draft",
		BindAddress: payload.BindAddress, Port: payload.Port, PublicHost: payload.PublicHost,
		TLSMode: payload.TLSMode, CertificateStatus: certificateStatus, Parameters: payload.Parameters, CreatedBy: currentActor(c),
	}
	if err := s.db.Create(&listener).Error; err != nil {
		respondDatabaseError(c, err)
		return
	}
	s.db.Create(&AuditEvent{Actor: listener.CreatedBy, Action: "listener.created", Resource: listener.ID})
	c.JSON(http.StatusCreated, listener)
}

const maxListenerCertificateSize int64 = 5 << 20

func (s *Server) uploadListenerCertificates(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2*maxListenerCertificateSize+(1<<20))
	var listener Listener
	if err := s.db.First(&listener, "id = ?", c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "listener not found"})
		return
	}
	if currentUser(c).Role != RoleSuperuser && listener.CreatedBy != currentActor(c) {
		c.JSON(http.StatusNotFound, gin.H{"error": "listener not found"})
		return
	}
	if listener.TLSMode != "external" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "certificate files are only used with external TLS material"})
		return
	}
	if listener.Status == "active" {
		respondError(c, problem(409, "disable the listener before replacing certificates"))
		return
	}

	certificate, err := c.FormFile("certificate")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "certificate file is required"})
		return
	}
	privateKey, err := c.FormFile("privateKey")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "private key file is required"})
		return
	}
	if !validCertificateFile(certificate.Filename) || !validCertificateFile(privateKey.Filename) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "certificate files must use PEM, CRT, CER, KEY, P12 or PFX extensions"})
		return
	}
	if certificate.Size < 1 || certificate.Size > maxListenerCertificateSize || privateKey.Size < 1 || privateKey.Size > maxListenerCertificateSize {
		c.JSON(http.StatusBadRequest, gin.H{"error": "each certificate file must be smaller than 5 MB"})
		return
	}

	storageDirectory := filepath.Join(s.config.CertificateStoragePath, listener.ID)
	if err := os.MkdirAll(storageDirectory, 0o700); err != nil {
		respondDatabaseError(c, err)
		return
	}
	certificatePath := filepath.Join(storageDirectory, uuid.NewString()+"-certificate"+strings.ToLower(filepath.Ext(certificate.Filename)))
	privateKeyPath := filepath.Join(storageDirectory, uuid.NewString()+"-private-key"+strings.ToLower(filepath.Ext(privateKey.Filename)))
	if _, _, err := persistListenerFile(certificate, certificatePath); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "could not store certificate file"})
		return
	}
	if _, _, err := persistListenerFile(privateKey, privateKeyPath); err != nil {
		_ = os.Remove(certificatePath)
		c.JSON(http.StatusBadRequest, gin.H{"error": "could not store private key file"})
		return
	}

	var oldCertificate, oldKey string
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := ownerScope(tx, c, "created_by").First(&listener, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		if listener.Status == "active" || listener.TLSMode != "external" {
			return problem(409, "listener configuration changed; disable it and retry")
		}
		oldCertificate, oldKey = listener.CertificateStoragePath, listener.PrivateKeyStoragePath
		listener.CertificateStatus = "uploaded"
		listener.CertificateFileName = filepath.Base(certificate.Filename)
		listener.PrivateKeyFileName = filepath.Base(privateKey.Filename)
		listener.CertificateFileSize = certificate.Size
		listener.PrivateKeyFileSize = privateKey.Size
		listener.CertificateStoragePath = certificatePath
		listener.PrivateKeyStoragePath = privateKeyPath
		if err := tx.Save(&listener).Error; err != nil {
			return err
		}
		return audit(tx, currentActor(c), "listener.certificates_uploaded", listener.ID)
	})
	if err != nil {
		_ = os.Remove(certificatePath)
		_ = os.Remove(privateKeyPath)
		respondError(c, err)
		return
	}
	if oldCertificate != "" {
		_ = os.Remove(oldCertificate)
	}
	if oldKey != "" {
		_ = os.Remove(oldKey)
	}
	c.JSON(http.StatusOK, listener)
}

func validCertificateFile(filename string) bool {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".pem", ".crt", ".cer", ".key", ".p12", ".pfx":
		return true
	default:
		return false
	}
}

func persistListenerFile(header *multipart.FileHeader, destination string) (int64, string, error) {
	source, err := header.Open()
	if err != nil {
		return 0, "", err
	}
	defer source.Close()

	target, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, "", err
	}
	defer target.Close()

	digest := sha256.New()
	written, err := io.Copy(io.MultiWriter(target, digest), io.LimitReader(source, maxListenerCertificateSize+1))
	if err != nil {
		_ = os.Remove(destination)
		return 0, "", err
	}
	if written > maxListenerCertificateSize {
		_ = os.Remove(destination)
		return 0, "", os.ErrInvalid
	}
	return written, hex.EncodeToString(digest.Sum(nil)), nil
}

func (s *Server) listMacros(c *gin.Context) {
	var macros []Macro
	if err := s.db.Order("kind, name").Find(&macros).Error; err != nil {
		respondDatabaseError(c, err)
		return
	}
	c.JSON(http.StatusOK, macros)
}

func respondDatabaseError(c *gin.Context, _ error) {
	c.JSON(http.StatusInternalServerError, gin.H{"error": "database operation failed"})
}
