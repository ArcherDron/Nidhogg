package app

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var fileOperations = map[string]bool{
	"list": true, "upload": true, "download": true,
	"archive": true, "unarchive": true, "execute": true,
}

func validateAgentPath(path string) error {
	path = strings.TrimSpace(path)
	if path == "" || len(path) > 4096 || strings.ContainsRune(path, 0) {
		return problem(http.StatusBadRequest, "an absolute agent path up to 4096 characters is required")
	}
	// Agents may expose all drives, but never accept a relative path. Windows
	// drive and UNC paths are accepted even though the API itself runs on Linux.
	if !strings.HasPrefix(path, `\\`) &&
		!(len(path) >= 3 && ((path[0] >= 'A' && path[0] <= 'Z') || (path[0] >= 'a' && path[0] <= 'z')) && path[1] == ':' && (path[2] == '\\' || path[2] == '/')) {
		return problem(http.StatusBadRequest, "agent paths must be absolute Windows drive or UNC paths")
	}
	return nil
}

func (s *Server) listFileJobs(c *gin.Context) {
	var client Client
	if err := ownerScope(s.db, c, "owner_email").First(&client, "id = ?", c.Param("id")).Error; err != nil {
		respondError(c, err)
		return
	}
	var jobs []FileJob
	if err := s.db.Where("client_id = ?", client.ID).Order("created_at desc").Limit(100).Find(&jobs).Error; err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, jobs)
}

func (s *Server) createFileJob(c *gin.Context) {
	var payload struct {
		Operation   string `json:"operation" binding:"required"`
		Path       string `json:"path" binding:"required"`
		Destination string `json:"destination"`
		ArchivePath string `json:"archivePath"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil || !fileOperations[payload.Operation] {
		respondError(c, problem(http.StatusBadRequest, "operation must be list, upload, download, archive, unarchive, or execute"))
		return
	}
	payload.Path = strings.TrimSpace(payload.Path)
	if err := validateAgentPath(payload.Path); err != nil {
		respondError(c, err)
		return
	}
	if payload.Destination != "" {
		if err := validateAgentPath(payload.Destination); err != nil {
			respondError(c, err)
			return
		}
	}
	if payload.ArchivePath != "" {
		if err := validateAgentPath(payload.ArchivePath); err != nil {
			respondError(c, err)
			return
		}
	}
	var job FileJob
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var client Client
		if err := ownerScope(tx, c, "owner_email").First(&client, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		job = FileJob{
			ID: uuid.NewString(), ClientID: client.ID, Operation: payload.Operation,
			Path: payload.Path, Destination: payload.Destination, ArchivePath: payload.ArchivePath,
			Status: "queued", RequestedBy: currentActor(c),
		}
		if err := tx.Create(&job).Error; err != nil {
			return err
		}
		return audit(tx, currentActor(c), "file.job.created", job.ID)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, job)
}

func (s *Server) fileJobDetails(c *gin.Context) {
	var job FileJob
	if err := ownerScope(s.db, c, "requested_by").First(&job, "id = ?", c.Param("id")).Error; err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, job)
}

func (s *Server) claimFileJob(c *gin.Context) {
	device := c.MustGet("device").(Client)
	var job FileJob
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("client_id = ? AND status = ?", device.ID, "queued").Order("created_at, id").First(&job).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return nil
			}
			return err
		}
		now := time.Now().UTC()
		job.Status, job.StartedAt = "running", &now
		return tx.Save(&job).Error
	})
	if err != nil {
		respondError(c, err)
		return
	}
	if job.ID == "" {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, job)
}

func (s *Server) reportFileJobResult(c *gin.Context) {
	var payload struct {
		Sequence int    `json:"sequence" binding:"required,min=1"`
		Status   string `json:"status" binding:"required,oneof=running completed failed cancelled"`
		Result   string `json:"result"`
		Error    string `json:"error"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil || len(payload.Result) > terminalOutputLimit {
		respondError(c, problem(http.StatusBadRequest, "provide sequence, status and a result of at most 1 MiB"))
		return
	}
	device := c.MustGet("device").(Client)
	var job FileJob
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ? AND client_id = ?", c.Param("id"), device.ID).First(&job).Error; err != nil {
			return err
		}
		if payload.Sequence == job.Sequence && payload.Result == job.Result && payload.Status == job.Status {
			return nil
		}
		if job.Status != "running" || payload.Sequence != job.Sequence+1 {
			return problem(http.StatusConflict, "file job is not running or result sequence is out of order")
		}
		job.Sequence, job.Status, job.Result, job.Error = payload.Sequence, payload.Status, payload.Result, payload.Error
		if payload.Status != "running" {
			now := time.Now().UTC()
			job.FinishedAt = &now
		}
		if err := tx.Save(&job).Error; err != nil {
			return err
		}
		return audit(tx, device.ID, "file.job.result", job.ID)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, job)
}
