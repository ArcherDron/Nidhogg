package app

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

func (s *Server) listAuditEvents(c *gin.Context) {
	query := s.db.Order("created_at DESC, id DESC").Limit(500)
	if actor := strings.TrimSpace(c.Query("actor")); actor != "" {
		query = query.Where("actor = ?", actor)
	}

	events := make([]AuditEvent, 0)
	if err := query.Find(&events).Error; err != nil {
		respondDatabaseError(c, err)
		return
	}
	c.JSON(http.StatusOK, events)
}
