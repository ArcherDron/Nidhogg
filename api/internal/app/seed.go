package app

import (
	"time"

	"gorm.io/gorm"
)

func seedDatabase(db *gorm.DB) error {
	now := time.Now().UTC()
	developmentPasswordHash, err := hashPassword("ChangeMe123!")
	if err != nil {
		return err
	}

	clients := []Client{
		{ID: "clt-aurora-01", Hostname: "WS-FIN-042", OwnerEmail: "nora@nidhogg.local", IPAddress: "10.24.8.42", OS: "Windows 11 Pro", Status: "online", Risk: "low", CPU: 18, Memory: 46, LastSeen: now.Add(-18 * time.Second), AgentBuild: "2.4.1"},
		{ID: "clt-aurora-02", Hostname: "SRV-DC-01", OwnerEmail: "nora@nidhogg.local", IPAddress: "10.24.0.10", OS: "Windows Server 2022", Status: "online", Risk: "guarded", CPU: 31, Memory: 64, LastSeen: now.Add(-31 * time.Second), AgentBuild: "2.4.1"},
		{ID: "clt-aurora-03", Hostname: "WS-OPS-117", OwnerEmail: "nora@nidhogg.local", IPAddress: "10.24.12.117", OS: "Windows 10 Enterprise", Status: "attention", Risk: "elevated", CPU: 76, Memory: 82, LastSeen: now.Add(-2 * time.Minute), AgentBuild: "2.3.8"},
		{ID: "clt-aurora-04", Hostname: "WS-ENG-208", OwnerEmail: "mika@nidhogg.local", IPAddress: "10.24.16.208", OS: "Windows 11 Pro", Status: "online", Risk: "low", CPU: 12, Memory: 38, LastSeen: now.Add(-42 * time.Second), AgentBuild: "2.4.1"},
		{ID: "clt-aurora-05", Hostname: "SRV-FILE-02", OwnerEmail: "mika@nidhogg.local", IPAddress: "10.24.0.24", OS: "Windows Server 2019", Status: "offline", Risk: "unknown", CPU: 0, Memory: 0, LastSeen: now.Add(-47 * time.Minute), AgentBuild: "2.3.8"},
	}
	for _, client := range clients {
		var existing Client
		result := db.Where("id = ?", client.ID).First(&existing)
		if result.Error == gorm.ErrRecordNotFound {
			if err := db.Create(&client).Error; err != nil {
				return err
			}
		} else if result.Error != nil {
			return result.Error
		} else if existing.OwnerEmail == "" {
			if err := db.Model(&existing).Update("owner_email", client.OwnerEmail).Error; err != nil {
				return err
			}
		}
		if err := db.Model(&Client{}).Where("id = ? AND owner_email = ''", client.ID).Update("owner_email", client.OwnerEmail).Error; err != nil {
			return err
		}
	}

	skills := []Skill{
		{Name: "Attack surface mapping", Description: "Correlate node signals and rank reachable paths by operational value.", Category: "Recon", RiskLevel: "Passive", Enabled: true},
		{Name: "Node reconnaissance", Description: "Inspect system identity, resources and command-channel telemetry.", Category: "Operations", RiskLevel: "Passive", Enabled: true},
		{Name: "Command planner", Description: "Stage scoped PowerShell actions with impact and authority checks.", Category: "Execution", RiskLevel: "Controlled", Enabled: true},
		{Name: "Identity graphing", Description: "Map operator identities, access roles and credential relationships.", Category: "Identity", RiskLevel: "Passive", Enabled: false},
		{Name: "Access path chaining", Description: "Model authorized movement paths across controlled Windows nodes.", Category: "Execution", RiskLevel: "Restricted", Enabled: false},
	}
	legacySkillNames := []string{"Threat triage", "Fleet diagnostics", "Command planner", "Identity audit", "Auto containment"}
	for index, skill := range skills {
		if err := db.Model(&Skill{}).Where("name = ?", legacySkillNames[index]).Updates(map[string]any{
			"name": skill.Name, "description": skill.Description, "category": skill.Category, "risk_level": skill.RiskLevel,
		}).Error; err != nil {
			return err
		}
	}
	for _, skill := range skills {
		if err := db.Where("name = ?", skill.Name).FirstOrCreate(&skill).Error; err != nil {
			return err
		}
	}

	lastActive := now.Add(-4 * time.Minute)
	admins := []Administrator{
		{Name: "Alex Morgan", Email: "alex@nidhogg.local", PasswordHash: developmentPasswordHash, Role: RoleSuperuser, Status: "active", LastActive: &lastActive},
		{Name: "Nora Chen", Email: "nora@nidhogg.local", PasswordHash: developmentPasswordHash, Role: RoleNormalUser, Status: "active", LastActive: timePtr(now.Add(-23 * time.Minute))},
		{Name: "Mika Reyes", Email: "mika@nidhogg.local", PasswordHash: developmentPasswordHash, Role: RoleNormalUser, Status: "active", LastActive: timePtr(now.Add(-3 * time.Hour))},
		{Name: "Jordan Bell", Email: "jordan@nidhogg.local", PasswordHash: developmentPasswordHash, Role: RoleNormalUser, Status: "invited"},
	}
	for _, admin := range admins {
		var existing Administrator
		result := db.Where("email = ?", admin.Email).First(&existing)
		if result.Error == gorm.ErrRecordNotFound {
			if err := db.Create(&admin).Error; err != nil {
				return err
			}
			continue
		}
		if result.Error != nil {
			return result.Error
		}
		updates := map[string]any{}
		if existing.Role != RoleNormalUser && existing.Role != RoleSuperuser {
			updates["role"] = admin.Role
		}
		if existing.PasswordHash == "" && existing.Status == "active" {
			updates["password_hash"] = developmentPasswordHash
		}
		if err := db.Model(&existing).Updates(updates).Error; err != nil {
			return err
		}
	}

	listeners := []Listener{
		{
			ID: "lst-aurora-https", Name: "Primary HTTPS ingress", Protocol: "https", Status: "draft",
			BindAddress: "0.0.0.0", Port: 8443, PublicHost: "control.nidhogg.local", TLSMode: "external",
			CertificateStatus: "missing",
			Parameters:        map[string]any{"path": "/agent/connect", "idleTimeoutSeconds": 90, "maxBodyBytes": 1048576},
			CreatedBy:         "nora@nidhogg.local",
		},
		{
			ID: "lst-aurora-wss", Name: "Realtime WSS channel", Protocol: "wss", Status: "draft",
			BindAddress: "127.0.0.1", Port: 9443, PublicHost: "stream.nidhogg.local", TLSMode: "automatic",
			CertificateStatus: "not_required",
			Parameters:        map[string]any{"path": "/realtime", "pingIntervalSeconds": 25, "maxMessageBytes": 262144},
			CreatedBy:         "mika@nidhogg.local",
		},
	}
	for _, listener := range listeners {
		var existing Listener
		result := db.Unscoped().Where("id = ?", listener.ID).First(&existing)
		if result.Error == gorm.ErrRecordNotFound {
			if err := db.Create(&listener).Error; err != nil {
				return err
			}
		} else if result.Error != nil {
			return result.Error
		} else if !existing.DeletedAt.Valid && existing.CreatedBy == "" {
			if err := db.Model(&existing).Update("created_by", listener.CreatedBy).Error; err != nil {
				return err
			}
		}
	}

	macros := []Macro{
		{Name: "agent.id", Kind: "variable", Description: "The enrolled agent identity at connection time.", Template: "{{ agent.id }}", Enabled: true, CreatedBy: "system"},
		{Name: "request.job_type", Kind: "variable", Description: "The type of work requested from the agent.", Template: "{{ request.job_type }}", Enabled: true, CreatedBy: "system"},
		{Name: "request.job_id", Kind: "variable", Description: "The identifier of the current request.", Template: "{{ request.job_id }}", Enabled: true, CreatedBy: "system"},
		{Name: "request.data", Kind: "variable", Description: "The request payload supplied to the agent.", Template: "{{ request.data }}", Enabled: true, CreatedBy: "system"},
		{Name: "answer.job_id", Kind: "variable", Description: "The job identifier returned in an agent answer.", Template: "{{ answer.job_id }}", Enabled: true, CreatedBy: "system"},
		{Name: "answer.data", Kind: "variable", Description: "The response payload returned by the agent.", Template: "{{ answer.data }}", Enabled: true, CreatedBy: "system"},
		{Name: "b64encode", Kind: "macro", Description: "Encode a value as standard base64.", Template: "{{ b64encode(request.data) }}", Enabled: true, CreatedBy: "system"},
		{Name: "b64decode", Kind: "macro", Description: "Decode a standard base64 value.", Template: "{{ b64decode(request.data) }}", Enabled: true, CreatedBy: "system"},
		{Name: "b64encode_url", Kind: "macro", Description: "Encode a value as URL-safe base64.", Template: "{{ b64encode_url(request.data) }}", Enabled: true, CreatedBy: "system"},
		{Name: "b64decode_url", Kind: "macro", Description: "Decode a URL-safe base64 value.", Template: "{{ b64decode_url(request.data) }}", Enabled: true, CreatedBy: "system"},
		{Name: "xor", Kind: "macro", Description: "XOR a value with a supplied key.", Template: "{{ xor(\"abcd\", request.data) }}", Enabled: true, CreatedBy: "system"},
		{Name: "random_char", Kind: "macro", Description: "Generate a random string with the requested length.", Template: "{{ random_char(16) }}", Enabled: true, CreatedBy: "system"},
	}
	fixedMacroNames := make([]string, 0, len(macros))
	for _, macro := range macros {
		fixedMacroNames = append(fixedMacroNames, macro.Name)
	}
	if err := db.Where("name NOT IN ?", fixedMacroNames).Delete(&Macro{}).Error; err != nil {
		return err
	}
	for _, macro := range macros {
		if err := db.Where("name = ?", macro.Name).Assign(map[string]any{
			"kind": macro.Kind, "description": macro.Description, "template": macro.Template,
			"enabled": true, "created_by": "system",
		}).FirstOrCreate(&macro).Error; err != nil {
			return err
		}
	}

	var messageCount int64
	if err := db.Model(&ChatMessage{}).Count(&messageCount).Error; err != nil {
		return err
	}
	if messageCount == 0 {
		welcome := ChatMessage{OwnerEmail: "system", Role: "assistant", Content: "Nidhogg AI online. I can map connected nodes, analyze access paths, or stage a scoped operation.", CreatedAt: now}
		if err := db.Create(&welcome).Error; err != nil {
			return err
		}
	}
	if err := db.Model(&ChatMessage{}).Where("owner_email = ''").Update("owner_email", "system").Error; err != nil {
		return err
	}
	if err := db.Model(&ChatMessage{}).Where("role = ? AND content LIKE ?", "assistant", "Sentinel is ready.%").Update("content", "Nidhogg AI online. I can map connected nodes, analyze access paths, or stage a scoped operation.").Error; err != nil {
		return err
	}

	// Preserve existing jobs while introducing per-agent execution records.
	var jobs []CommandJob
	if err := db.Find(&jobs).Error; err != nil {
		return err
	}
	for _, job := range jobs {
		var count int64
		if err := db.Model(&CommandExecution{}).Where("job_id = ?", job.ID).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		var targets []Client
		query := db.Where("id = ?", job.TargetID)
		if job.Scope == "all" {
			query = db.Where("status != ?", "offline")
		}
		if err := query.Find(&targets).Error; err != nil {
			return err
		}
		for _, client := range targets {
			if err := db.Create(&CommandExecution{ID: job.ID + "-" + client.ID, JobID: job.ID, ClientID: client.ID, Hostname: client.Hostname, Status: job.Status}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func timePtr(value time.Time) *time.Time {
	return &value
}
