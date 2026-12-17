package app

import (
	"gorm.io/gorm"
	"time"
)

type Client struct {
	ID             string    `json:"id" gorm:"primaryKey"`
	Hostname       string    `json:"hostname" gorm:"uniqueIndex"`
	OwnerEmail     string    `json:"-" gorm:"index"`
	IPAddress      string    `json:"ipAddress"`
	OS             string    `json:"os"`
	Status         string    `json:"status"`
	Risk           string    `json:"risk"`
	CPU            int       `json:"cpu"`
	Memory         int       `json:"memory"`
	LastSeen       time.Time `json:"lastSeen"`
	AgentBuild     string    `json:"agentBuild"`
	ListenerID     string    `json:"listenerId,omitempty" gorm:"index"`
	TokenHash      string    `json:"-" gorm:"index"`
	TerminalShells []string  `json:"terminalShells" gorm:"serializer:json;type:text"`
}

type Skill struct {
	ID          uint      `json:"id" gorm:"primaryKey"`
	Name        string    `json:"name" gorm:"uniqueIndex"`
	Description string    `json:"description"`
	Category    string    `json:"category"`
	RiskLevel   string    `json:"riskLevel"`
	Enabled     bool      `json:"enabled"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type Administrator struct {
	ID           uint       `json:"id" gorm:"primaryKey"`
	Name         string     `json:"name"`
	Email        string     `json:"email" gorm:"uniqueIndex"`
	PasswordHash string     `json:"-"`
	Role         string     `json:"role"`
	Status       string     `json:"status"`
	LastActive   *time.Time `json:"lastActive"`
	CreatedAt    time.Time  `json:"createdAt"`
}

type CommandJob struct {
	ID          string     `json:"id" gorm:"primaryKey"`
	Command     string     `json:"command"`
	Scope       string     `json:"scope"`
	TargetID    string     `json:"targetId,omitempty"`
	TargetCount int        `json:"targetCount"`
	Status      string     `json:"status"`
	RequestedBy string     `json:"requestedBy"`
	CreatedAt   time.Time  `json:"createdAt"`
	ApprovedBy  string     `json:"approvedBy,omitempty"`
	ApprovedAt  *time.Time `json:"approvedAt,omitempty"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

type Listener struct {
	ID                     string         `json:"id" gorm:"primaryKey"`
	Name                   string         `json:"name"`
	Protocol               string         `json:"protocol"`
	Status                 string         `json:"status"`
	BindAddress            string         `json:"bindAddress"`
	Port                   int            `json:"port"`
	PublicHost             string         `json:"publicHost"`
	TLSMode                string         `json:"tlsMode"`
	CertificateStatus      string         `json:"certificateStatus"`
	CertificateFileName    string         `json:"certificateFileName,omitempty"`
	PrivateKeyFileName     string         `json:"privateKeyFileName,omitempty"`
	CertificateFileSize    int64          `json:"certificateFileSize,omitempty"`
	PrivateKeyFileSize     int64          `json:"privateKeyFileSize,omitempty"`
	CertificateStoragePath string         `json:"-"`
	PrivateKeyStoragePath  string         `json:"-"`
	Parameters             map[string]any `json:"parameters" gorm:"serializer:json;type:text"`
	CreatedBy              string         `json:"createdBy"`
	CreatedAt              time.Time      `json:"createdAt"`
	UpdatedAt              time.Time      `json:"updatedAt"`
	DeletedAt              gorm.DeletedAt `json:"-" gorm:"index"`
}

// Each job freezes its target set at creation. Agents can only claim their own task.
type CommandExecution struct {
	ID         string     `json:"id" gorm:"primaryKey"`
	JobID      string     `json:"jobId" gorm:"uniqueIndex:job_client;index"`
	ClientID   string     `json:"clientId" gorm:"uniqueIndex:job_client;index"`
	Hostname   string     `json:"hostname"`
	Status     string     `json:"status"`
	Output     string     `json:"output"`
	ExitCode   *int       `json:"exitCode"`
	Sequence   int        `json:"sequence"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

type TerminalSession struct {
	ID         string     `json:"id" gorm:"primaryKey"`
	ClientID   string     `json:"clientId" gorm:"index"`
	OwnerEmail string     `json:"ownerEmail"`
	Shell      string     `json:"shell"`
	Status     string     `json:"status"`
	CreatedBy  string     `json:"createdBy"`
	CreatedAt  time.Time  `json:"createdAt"`
	ClosedAt   *time.Time `json:"closedAt,omitempty"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

type TerminalCommand struct {
	ID          string     `json:"id" gorm:"primaryKey"`
	SessionID   string     `json:"sessionId" gorm:"index"`
	ClientID    string     `json:"clientId" gorm:"index"`
	Shell       string     `json:"shell"`
	Command     string     `json:"command"`
	Status      string     `json:"status"`
	Output      string     `json:"output"`
	ExitCode    *int       `json:"exitCode"`
	Sequence    int        `json:"sequence"`
	RequestedBy string     `json:"requestedBy"`
	CreatedAt   time.Time  `json:"createdAt"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

type FileJob struct {
	ID          string     `json:"id" gorm:"primaryKey"`
	ClientID    string     `json:"clientId" gorm:"index"`
	Operation   string     `json:"operation"`
	Path        string     `json:"path"`
	Destination string     `json:"destination,omitempty"`
	ArchivePath string     `json:"archivePath,omitempty"`
	Status      string     `json:"status"`
	Result      string     `json:"result,omitempty"`
	Error       string     `json:"error,omitempty"`
	RequestedBy string     `json:"requestedBy"`
	Sequence    int        `json:"sequence"`
	CreatedAt   time.Time  `json:"createdAt"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

type EnrollmentToken struct {
	ID         string     `json:"id" gorm:"primaryKey"`
	ListenerID string     `json:"listenerId" gorm:"index"`
	OwnerEmail string     `json:"ownerEmail"`
	CreatedBy  string     `json:"createdBy"`
	TokenHash  string     `json:"-" gorm:"uniqueIndex"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	UsedAt     *time.Time `json:"usedAt,omitempty"`
	RevokedAt  *time.Time `json:"revokedAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type Invitation struct {
	ID        string     `json:"id" gorm:"primaryKey"`
	UserID    uint       `json:"userId" gorm:"index"`
	TokenHash string     `json:"-" gorm:"uniqueIndex"`
	ExpiresAt time.Time  `json:"expiresAt"`
	UsedAt    *time.Time `json:"usedAt,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
}

type ClientTelemetry struct {
	ID        uint      `json:"id" gorm:"primaryKey"`
	ClientID  string    `json:"clientId" gorm:"index:client_time"`
	CPU       int       `json:"cpu"`
	Memory    int       `json:"memory"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt" gorm:"index:client_time"`
}

type Macro struct {
	ID          uint      `json:"id" gorm:"primaryKey"`
	Name        string    `json:"name" gorm:"uniqueIndex"`
	Kind        string    `json:"kind"`
	Description string    `json:"description"`
	Template    string    `json:"template"`
	Enabled     bool      `json:"enabled"`
	CreatedBy   string    `json:"createdBy"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type Session struct {
	ID        string    `json:"-" gorm:"primaryKey"`
	UserID    uint      `json:"-"`
	TokenHash string    `json:"-" gorm:"uniqueIndex"`
	ExpiresAt time.Time `json:"-"`
	CreatedAt time.Time `json:"-"`
}

type ChatMessage struct {
	ID         uint      `json:"id" gorm:"primaryKey"`
	OwnerEmail string    `json:"-"`
	Role       string    `json:"role"`
	Content    string    `json:"content"`
	CreatedAt  time.Time `json:"createdAt"`
}

type AuditEvent struct {
	ID        uint      `json:"id" gorm:"primaryKey"`
	Actor     string    `json:"actor"`
	Action    string    `json:"action"`
	Resource  string    `json:"resource"`
	CreatedAt time.Time `json:"createdAt"`
}
