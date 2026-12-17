package app

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (s *Server) requestConversationJob(c *gin.Context) {
	device := c.MustGet("device").(Client)
	var request JobRequest
	if err := c.ShouldBindJSON(&request); err != nil || request.AgentID != device.ID {
		respondError(c, problem(http.StatusBadRequest, "agent_id must match the authenticated device"))
		return
	}
	var assignment JobAssignment
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var listener Listener
		if err := tx.First(&listener, "id = ? AND status = ?", device.ListenerID, "active").Error; err != nil {
			return problem(http.StatusConflict, "listener is disabled")
		}
		var executions []CommandExecution
		if err := tx.Where("client_id = ? AND status = ?", device.ID, "queued").
			Order("updated_at, id").Find(&executions).Error; err != nil {
			return err
		}
		for _, execution := range executions {
			var job CommandJob
			if err := tx.First(&job, "id = ?", execution.JobID).Error; err != nil {
				return err
			}
			if job.Status != "queued" && job.Status != "running" {
				continue
			}
			var requester Administrator
			if err := tx.Where("email = ? AND status = ?", job.RequestedBy, "active").First(&requester).Error; err != nil {
				continue
			}
			if requester.Role != RoleSuperuser && (device.OwnerEmail != requester.Email || job.Scope == "all") {
				continue
			}
			now := time.Now().UTC()
			execution.Status, execution.StartedAt = "running", &now
			if err := tx.Save(&execution).Error; err != nil {
				return err
			}
			if err := refreshJobStatus(tx, job.ID); err != nil {
				return err
			}
			assignment = JobAssignment{
				AgentID: device.ID, JobID: job.ID, JobType: "render_cmd",
				Data: job.Command,
			}
			return nil
		}
		return nil
	})
	if err != nil {
		respondError(c, err)
		return
	}
	if assignment.JobID == "" {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, assignment)
}

func (s *Server) reportConversationResult(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	var result JobResult
	if err := c.ShouldBindJSON(&result); err != nil || len(result.Data) > 1<<20 {
		respondError(c, problem(http.StatusBadRequest, "provide a valid job result with data of at most 1 MiB"))
		return
	}
	device := c.MustGet("device").(Client)
	if result.AgentID != device.ID || result.JobID != c.Param("id") {
		respondError(c, problem(http.StatusBadRequest, "result identity does not match the request"))
		return
	}
	if err := result.Validate(); err != nil {
		respondError(c, problem(http.StatusBadRequest, err.Error()))
		return
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var execution CommandExecution
		if err := tx.Where("job_id = ? AND client_id = ?", result.JobID, device.ID).First(&execution).Error; err != nil {
			return err
		}
		targetStatus := map[string]string{
			"success": "completed", "failed": "failed", "cancelled": "cancelled",
		}[result.Status]
		if execution.Status == targetStatus && execution.Output == result.Data {
			return nil
		}
		if execution.Status != "running" && execution.Status != "cancelling" {
			return problem(http.StatusConflict, "job is not running")
		}
		execution.Status, execution.Output = targetStatus, result.Data
		execution.Sequence++
		if targetStatus == "completed" {
			code := 0
			execution.ExitCode = &code
		} else if targetStatus == "failed" {
			code := 1
			execution.ExitCode = &code
		} else {
			execution.ExitCode = nil
		}
		now := time.Now().UTC()
		execution.FinishedAt = &now
		if err := tx.Save(&execution).Error; err != nil {
			return err
		}
		if err := refreshJobStatus(tx, execution.JobID); err != nil {
			return err
		}
		return audit(tx, device.ID, "command.result", execution.ID)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
