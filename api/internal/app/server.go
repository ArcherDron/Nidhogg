package app

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type Config struct {
	DatabasePath           string
	AIBaseURL              string
	AIAPIKey               string
	AIModel                string
	AllowedOrigin          string
	CertificateStoragePath string
	SMTPAddress            string
	SMTPUsername           string
	SMTPPassword           string
	SMTPFrom               string
	AgentSourcePath        string
	AgentBinaryName        string
	MSVCWineLinker         string
	CargoPath              string
}

type Server struct {
	db         *gorm.DB
	router     *gin.Engine
	config     Config
	httpClient *http.Client
}

func NewServer(config Config) (*Server, error) {
	if config.DatabasePath == "" {
		config.DatabasePath = "nidhogg.db"
	}
	if config.AIModel == "" {
		config.AIModel = "nidhogg-operator"
	}
	if config.AllowedOrigin == "" {
		config.AllowedOrigin = "http://localhost:3000"
	}
	if config.CertificateStoragePath == "" {
		config.CertificateStoragePath = "listener-certs"
	}

	db, err := gorm.Open(sqlite.Open(config.DatabasePath), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	// Serialize SQLite transactions, including token consumption and state transitions.
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&Client{}, &Skill{}, &Administrator{}, &CommandJob{}, &CommandExecution{}, &TerminalSession{}, &TerminalCommand{}, &FileJob{}, &Listener{}, &EnrollmentToken{}, &Invitation{}, &ClientTelemetry{}, &Macro{}, &Session{}, &ChatMessage{}, &AuditEvent{}); err != nil {
		return nil, fmt.Errorf("migrate database: %w", err)
	}
	if err := seedDatabase(db); err != nil {
		return nil, fmt.Errorf("seed database: %w", err)
	}

	server := &Server{
		db:         db,
		config:     config,
		httpClient: &http.Client{Timeout: 35 * time.Second},
	}
	server.router = server.routes()
	return server, nil
}

func (s *Server) Router() *gin.Engine {
	return s.router
}

func (s *Server) routes() *gin.Engine {
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery(), s.cors())

	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "nidhogg-api"})
	})

	auth := router.Group("/api/v1/auth")
	{
		auth.POST("/login", s.login)
		auth.GET("/me", s.requireAuth(), s.me)
		auth.POST("/logout", s.requireAuth(), s.logout)
		auth.POST("/accept-invitation", s.acceptInvitation)
	}

	devices := router.Group("/api/v1/device")
	devices.POST("/enroll", s.enrollDevice)
	devices.POST("/heartbeat", s.requireDevice(), s.deviceHeartbeat)
	devices.POST("/tasks/claim", s.requireDevice(), s.claimTask)
	devices.POST("/tasks/:id/results", s.requireDevice(), s.reportResult)
	devices.GET("/tasks/:id", s.requireDevice(), s.deviceTask)
	devices.POST("/terminal/capabilities", s.requireDevice(), s.reportTerminalCapabilities)
	devices.POST("/terminal/claim", s.requireDevice(), s.claimTerminalCommand)
	devices.GET("/terminal/commands/:id", s.requireDevice(), s.terminalCommandStatus)
	devices.POST("/terminal/commands/:id/results", s.requireDevice(), s.reportTerminalResult)
	devices.POST("/jobs/request", s.requireDevice(), s.requestConversationJob)
	devices.POST("/jobs/:id/result", s.requireDevice(), s.reportConversationResult)
	devices.POST("/files/claim", s.requireDevice(), s.claimFileJob)
	devices.POST("/files/jobs/:id/results", s.requireDevice(), s.reportFileJobResult)

	transport := router.Group("/api/v1/transport/listeners/:listenerId")
	transport.POST("/https", s.communicationHTTPS)
	transport.GET("/wss", s.communicationWSS)

	api := router.Group("/api/v1", s.requireAuth())
	{
		api.GET("/dashboard", s.dashboard)
		api.GET("/clients", s.listClients)
		api.GET("/clients/:id", s.clientDetails)
		api.GET("/clients/:id/terminal/capabilities", s.terminalCapabilities)
		api.GET("/clients/:id/files/jobs", s.listFileJobs)
		api.POST("/clients/:id/files/jobs", s.createFileJob)
		api.GET("/files/jobs/:id", s.fileJobDetails)
		api.POST("/clients/:id/terminal/sessions", s.createTerminalSession)
		api.GET("/terminal/sessions/:id", s.terminalSessionDetails)
		api.POST("/terminal/sessions/:id/commands", s.createTerminalCommand)
		api.POST("/terminal/sessions/:id/close", s.closeTerminalSession)
		api.GET("/skills", s.listSkills)
		api.PATCH("/skills/:id", requireRole(RoleSuperuser), s.updateSkill)
		api.GET("/administrators", requireRole(RoleSuperuser), s.listAdministrators)
		api.POST("/administrators", requireRole(RoleSuperuser), s.createAdministrator)
		api.PATCH("/administrators/:id", requireRole(RoleSuperuser), s.updateAdministrator)
		api.POST("/administrators/:id/invitation", requireRole(RoleSuperuser), s.resendInvitation)
		api.GET("/audit-events", requireRole(RoleSuperuser), s.listAuditEvents)
		api.GET("/commands", s.listCommands)
		api.POST("/commands", s.createCommand)
		api.GET("/commands/:id", s.commandDetails)
		api.POST("/commands/:id/approve", requireRole(RoleSuperuser), s.approveCommand)
		api.POST("/commands/:id/cancel", s.cancelCommand)
		api.GET("/listeners", s.listListeners)
		api.POST("/listeners", s.createListener)
		api.GET("/listeners/:id", s.listenerDetails)
		api.PATCH("/listeners/:id", s.updateListener)
		api.DELETE("/listeners/:id", s.deleteListener)
		api.POST("/listeners/:id/activate", s.activateListener)
		api.POST("/listeners/:id/disable", s.disableListener)
		api.POST("/listeners/:id/certificates", s.uploadListenerCertificates)
		api.POST("/listeners/:id/agent-build", s.buildListenerAgent)
		api.GET("/enrollment-tokens", s.listEnrollmentTokens)
		api.POST("/enrollment-tokens", s.createEnrollmentToken)
		api.DELETE("/enrollment-tokens/:id", s.revokeEnrollmentToken)
		api.GET("/macros", s.listMacros)
		api.GET("/agent/messages", s.listMessages)
		api.GET("/agent/status", s.agentStatus)
		api.POST("/agent/chat", s.chat)
	}

	return router
}

func (s *Server) cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin == s.config.AllowedOrigin || (origin == "" && strings.HasPrefix(c.Request.URL.Path, "/")) {
			c.Header("Access-Control-Allow-Origin", s.config.AllowedOrigin)
			c.Header("Vary", "Origin")
		}
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
