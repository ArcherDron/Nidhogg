package app

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func createExecutions(tx *gorm.DB, job *CommandJob, clients []Client) error {
	if err := tx.Create(job).Error; err != nil {
		return err
	}
	for _, client := range clients {
		task := CommandExecution{ID: uuid.NewString(), JobID: job.ID, ClientID: client.ID, Hostname: client.Hostname, Status: job.Status}
		if err := tx.Create(&task).Error; err != nil {
			return err
		}
	}
	return audit(tx, job.RequestedBy, "command.created", job.ID)
}

func (s *Server) commandDetails(c *gin.Context) {
	var job CommandJob
	var tasks = []CommandExecution{}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := ownerScope(tx, c, "requested_by").First(&job, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		return tx.Where("job_id = ?", job.ID).Order("hostname, id").Find(&tasks).Error
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, gin.H{"job": job, "executions": tasks})
}

func (s *Server) approveCommand(c *gin.Context) {
	var job CommandJob
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&job, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		if job.Status != "awaiting approval" {
			return problem(409, "only pending commands can be approved")
		}
		if job.RequestedBy == currentActor(c) {
			return problem(403, "a different superuser must approve this command")
		}
		now := time.Now().UTC()
		job.Status, job.ApprovedBy, job.ApprovedAt = "queued", currentActor(c), &now
		if err := tx.Save(&job).Error; err != nil {
			return err
		}
		if err := tx.Model(&CommandExecution{}).Where("job_id = ? AND status = ?", job.ID, "awaiting approval").Update("status", "queued").Error; err != nil {
			return err
		}
		return audit(tx, currentActor(c), "command.approved", job.ID)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, job)
}

func (s *Server) cancelCommand(c *gin.Context) {
	var job CommandJob
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := ownerScope(tx, c, "requested_by").First(&job, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		if job.Status != "queued" && job.Status != "awaiting approval" && job.Status != "running" && job.Status != "cancelling" {
			return problem(409, "command has already finished")
		}
		now := time.Now().UTC()
		if err := tx.Model(&CommandExecution{}).Where("job_id = ? AND status IN ?", job.ID, []string{"queued", "awaiting approval"}).Updates(map[string]any{"status": "cancelled", "finished_at": now}).Error; err != nil {
			return err
		}
		if err := tx.Model(&CommandExecution{}).Where("job_id = ? AND status = ?", job.ID, "running").Update("status", "cancelling").Error; err != nil {
			return err
		}
		if err := refreshJobStatus(tx, job.ID); err != nil {
			return err
		}
		if err := tx.First(&job, "id = ?", job.ID).Error; err != nil {
			return err
		}
		return audit(tx, currentActor(c), "command.cancellation_requested", job.ID)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, job)
}

func refreshJobStatus(tx *gorm.DB, jobID string) error {
	var tasks []CommandExecution
	if err := tx.Where("job_id = ?", jobID).Find(&tasks).Error; err != nil {
		return err
	}
	counts := map[string]int{}
	for _, task := range tasks {
		counts[task.Status]++
	}
	status := "completed"
	switch {
	case counts["cancelling"] > 0:
		status = "cancelling"
	case counts["running"] > 0:
		status = "running"
	case counts["queued"] > 0:
		status = "queued"
	case counts["awaiting approval"] > 0:
		status = "awaiting approval"
	case counts["failed"] > 0:
		status = "failed"
	case counts["cancelled"] > 0 || len(tasks) == 0:
		status = "cancelled"
	}
	var finished *time.Time
	if status == "completed" || status == "failed" || status == "cancelled" {
		now := time.Now().UTC()
		finished = &now
	}
	return tx.Model(&CommandJob{}).Where("id = ?", jobID).Updates(map[string]any{"status": status, "finished_at": finished}).Error
}

func (s *Server) claimTask(c *gin.Context) {
	device := c.MustGet("device").(Client)
	var task CommandExecution
	var job CommandJob
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var listener Listener
		if err := tx.First(&listener, "id = ? AND status = ?", device.ListenerID, "active").Error; err != nil {
			return problem(409, "listener is disabled")
		}
		// Owner and requester roles are rechecked at claim time.
		var candidates []CommandExecution
		if err := tx.Where("client_id = ? AND status = ?", device.ID, "queued").Order("updated_at, id").Find(&candidates).Error; err != nil {
			return err
		}
		for _, candidate := range candidates {
			if err := tx.First(&job, "id = ?", candidate.JobID).Error; err != nil {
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
			task = candidate
			now := time.Now().UTC()
			task.Status, task.StartedAt = "running", &now
			if err := tx.Save(&task).Error; err != nil {
				return err
			}
			return refreshJobStatus(tx, job.ID)
		}
		return nil
	})
	if err != nil {
		respondError(c, err)
		return
	}
	if task.ID == "" {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(200, gin.H{"execution": task, "command": job.Command})
}

func (s *Server) deviceTask(c *gin.Context) {
	device := c.MustGet("device").(Client)
	var task CommandExecution
	if err := s.db.First(&task, "id = ? AND client_id = ?", c.Param("id"), device.ID).Error; err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, gin.H{"status": task.Status, "sequence": task.Sequence})
}

func (s *Server) reportResult(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	var p struct {
		Sequence int    `json:"sequence" binding:"required,min=1"`
		Status   string `json:"status" binding:"required,oneof=running completed failed cancelled"`
		Output   string `json:"output"`
		ExitCode *int   `json:"exitCode"`
	}
	if err := c.ShouldBindJSON(&p); err != nil || len(p.Output) > 1<<20 {
		respondError(c, problem(400, "provide sequence, status and cumulative output of at most 1 MiB"))
		return
	}
	if (p.Status == "completed" || p.Status == "failed") && p.ExitCode == nil {
		respondError(c, problem(400, "terminal results require exitCode"))
		return
	}
	if p.Status == "completed" && *p.ExitCode != 0 {
		respondError(c, problem(400, "completed results require exitCode 0"))
		return
	}
	device := c.MustGet("device").(Client)
	var task CommandExecution
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&task, "id = ? AND client_id = ?", c.Param("id"), device.ID).Error; err != nil {
			return err
		}
		if p.Sequence == task.Sequence && p.Output == task.Output &&
			(p.Status == task.Status || (p.Status == "running" && task.Status == "cancelling")) &&
			((p.ExitCode == nil && task.ExitCode == nil) || (p.ExitCode != nil && task.ExitCode != nil && *p.ExitCode == *task.ExitCode)) {
			return nil
		}
		if task.Status != "running" && task.Status != "cancelling" {
			return problem(409, "task is not running")
		}
		if p.Sequence != task.Sequence+1 {
			return problem(409, "result sequence is out of order")
		}
		status := p.Status
		if task.Status == "cancelling" && status == "running" {
			status = "cancelling"
		}
		task.Output, task.Sequence, task.Status, task.ExitCode = p.Output, p.Sequence, status, p.ExitCode
		if status != "running" && status != "cancelling" {
			now := time.Now().UTC()
			task.FinishedAt = &now
		}
		if err := tx.Save(&task).Error; err != nil {
			return err
		}
		if err := refreshJobStatus(tx, task.JobID); err != nil {
			return err
		}
		if task.FinishedAt != nil {
			return audit(tx, device.ID, "command.result", task.ID)
		}
		return nil
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, task)
}
