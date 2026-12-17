package app

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (s *Server) updateAdministrator(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		respondError(c, problem(400, "invalid operator id"))
		return
	}
	var p struct {
		Role   *string `json:"role"`
		Status *string `json:"status"`
	}
	if err := c.ShouldBindJSON(&p); err != nil || (p.Role == nil && p.Status == nil) {
		respondError(c, problem(400, "role or status is required"))
		return
	}
	if p.Role != nil && *p.Role != RoleNormalUser && *p.Role != RoleSuperuser {
		respondError(c, problem(400, "unsupported role"))
		return
	}
	if p.Status != nil && *p.Status != "active" && *p.Status != "disabled" {
		respondError(c, problem(400, "status must be active or disabled"))
		return
	}
	var user Administrator
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&user, uint(id)).Error; err != nil {
			return err
		}
		role, status := user.Role, user.Status
		if p.Role != nil {
			role = *p.Role
		}
		if p.Status != nil {
			status = *p.Status
		}
		if user.Role == RoleSuperuser && user.Status == "active" && (role != RoleSuperuser || status != "active") {
			var count int64
			if err := tx.Model(&Administrator{}).Where("role = ? AND status = ?", RoleSuperuser, "active").Count(&count).Error; err != nil {
				return err
			}
			if count <= 1 {
				return problem(409, "at least one active superuser is required")
			}
		}
		if status == "active" && user.Status == "disabled" && user.PasswordHash == "" {
			status = "invited"
		}
		if status == "active" && user.Status == "invited" {
			return problem(409, "this operator must accept an invitation first")
		}
		if status == "disabled" && user.Status == "invited" {
			user.PasswordHash = ""
		}
		user.Role, user.Status = role, status
		if err := tx.Save(&user).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", user.ID).Delete(&Session{}).Error; err != nil {
			return err
		}
		if status == "disabled" {
			if err := tx.Where("user_id = ?", user.ID).Delete(&Invitation{}).Error; err != nil {
				return err
			}
			if err := tx.Model(&EnrollmentToken{}).Where("owner_email = ? AND used_at IS NULL", user.Email).Update("revoked_at", time.Now().UTC()).Error; err != nil {
				return err
			}
		}
		return audit(tx, currentActor(c), "administrator.updated", user.Email)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, user)
}

func (s *Server) resendInvitation(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		respondError(c, problem(400, "invalid operator id"))
		return
	}
	secret, err := randomToken()
	if err != nil {
		respondError(c, err)
		return
	}
	var user Administrator
	invitation := Invitation{ID: uuid.NewString(), UserID: uint(id), TokenHash: hashToken(secret), ExpiresAt: time.Now().UTC().Add(48 * time.Hour)}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&user, uint(id)).Error; err != nil {
			return err
		}
		if user.Status != "invited" {
			return problem(409, "only invited operators can receive an invitation")
		}
		if err := tx.Where("user_id = ?", user.ID).Delete(&Invitation{}).Error; err != nil {
			return err
		}
		if err := tx.Create(&invitation).Error; err != nil {
			return err
		}
		return audit(tx, currentActor(c), "administrator.invitation_issued", user.Email)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	// Fragment keeps the bearer token out of HTTP request/access logs.
	link := strings.TrimRight(s.config.AllowedOrigin, "/") + "/accept-invitation#token=" + secret
	delivery := "manual"
	if s.config.SMTPAddress != "" {
		delivery = "sent"
		if err := s.sendInvitationEmail(user.Email, link); err != nil {
			delivery = "failed"
		}
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"url": link, "expiresAt": invitation.ExpiresAt, "delivery": delivery, "email": user.Email})
}

func (s *Server) acceptInvitation(c *gin.Context) {
	var p struct {
		Token    string `json:"token" binding:"required"`
		Password string `json:"password" binding:"required,min=8,max=72"`
	}
	if err := c.ShouldBindJSON(&p); err != nil {
		respondError(c, problem(400, "token and password (8–72 characters) are required"))
		return
	}
	password, err := hashPassword(p.Password)
	if err != nil {
		respondError(c, problem(400, "password must be at most 72 bytes"))
		return
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		var invitation Invitation
		if err := tx.Where("token_hash = ? AND expires_at > ? AND used_at IS NULL", hashToken(p.Token), now).First(&invitation).Error; err != nil {
			return problem(400, "invitation is invalid or expired")
		}
		var user Administrator
		if err := tx.First(&user, invitation.UserID).Error; err != nil {
			return err
		}
		if user.Status != "invited" {
			return problem(409, "account is not awaiting an invitation")
		}
		if err := tx.Model(&user).Updates(map[string]any{"password_hash": password, "status": "active"}).Error; err != nil {
			return err
		}
		if err := tx.Model(&invitation).Update("used_at", now).Error; err != nil {
			return err
		}
		return audit(tx, user.Email, "administrator.invitation_accepted", invitation.ID)
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.Status(204)
}

func (s *Server) sendInvitationEmail(recipient, link string) error {
	from, err := mail.ParseAddress(s.config.SMTPFrom)
	if err != nil {
		return err
	}
	to, err := mail.ParseAddress(recipient)
	if err != nil {
		return err
	}
	host, _, err := net.SplitHostPort(s.config.SMTPAddress)
	if err != nil {
		return err
	}
	connection, err := net.DialTimeout("tcp", s.config.SMTPAddress, 10*time.Second)
	if err != nil {
		return err
	}
	defer connection.Close()
	if err := connection.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		return err
	}
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
		return err
	}
	if s.config.SMTPUsername != "" {
		if err := client.Auth(smtp.PlainAuth("", s.config.SMTPUsername, s.config.SMTPPassword, host)); err != nil {
			return err
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return err
	}
	if err := client.Rcpt(to.Address); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	message := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: Nidhogg operator invitation\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nAccept your invitation within 48 hours:\r\n%s\r\n", from.String(), to.String(), link)
	if _, err := writer.Write([]byte(message)); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}
