package app

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const (
	RoleSuperuser  = "Superuser"
	RoleNormalUser = "Normal user"
	sessionCookie  = "nidhogg_session"
	sessionTTL     = 12 * time.Hour
)

func (s *Server) login(c *gin.Context) {
	var payload struct {
		Email    string `json:"email" binding:"required,email"`
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email and password are required"})
		return
	}

	var user Administrator
	if err := s.db.Where("email = ?", strings.ToLower(strings.TrimSpace(payload.Email))).First(&user).Error; err != nil ||
		user.Status != "active" || bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(payload.Password)) != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}

	token, err := randomToken()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create session"})
		return
	}
	session := Session{ID: uuid.NewString(), UserID: user.ID, TokenHash: hashToken(token), ExpiresAt: time.Now().UTC().Add(sessionTTL)}
	if err := s.db.Create(&session).Error; err != nil {
		respondDatabaseError(c, err)
		return
	}
	now := time.Now().UTC()
	s.db.Model(&user).Updates(map[string]any{"last_active": now})
	user.LastActive = &now
	setSessionCookie(c, token)
	c.JSON(http.StatusOK, user)
}

func (s *Server) me(c *gin.Context) {
	c.JSON(http.StatusOK, currentUser(c))
}

func (s *Server) logout(c *gin.Context) {
	if token, err := c.Cookie(sessionCookie); err == nil {
		s.db.Where("token_hash = ?", hashToken(token)).Delete(&Session{})
	}
	clearSessionCookie(c)
	c.Status(http.StatusNoContent)
}

func (s *Server) requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(sessionCookie)
		if err != nil || token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			c.Abort()
			return
		}

		var session Session
		if err := s.db.Where("token_hash = ?", hashToken(token)).First(&session).Error; err != nil || session.ExpiresAt.Before(time.Now().UTC()) {
			if err == nil {
				s.db.Delete(&session)
			}
			clearSessionCookie(c)
			c.JSON(http.StatusUnauthorized, gin.H{"error": "session expired"})
			c.Abort()
			return
		}

		var user Administrator
		if err := s.db.First(&user, session.UserID).Error; err != nil || user.Status != "active" {
			clearSessionCookie(c)
			c.JSON(http.StatusUnauthorized, gin.H{"error": "account unavailable"})
			c.Abort()
			return
		}
		c.Set("authUser", user)
		c.Next()
	}
}

func requireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := currentUser(c)
		if user.Role != role {
			c.JSON(http.StatusForbidden, gin.H{"error": "this action requires " + role + " access"})
			c.Abort()
			return
		}
		c.Next()
	}
}

func currentUser(c *gin.Context) Administrator {
	value, exists := c.Get("authUser")
	if !exists {
		return Administrator{}
	}
	return value.(Administrator)
}

func currentActor(c *gin.Context) string {
	user := currentUser(c)
	if user.Email == "" {
		return "system"
	}
	return user.Email
}

func randomToken() (string, error) {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

func hashToken(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

func setSessionCookie(c *gin.Context, token string) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", MaxAge: int(sessionTTL.Seconds()),
		HttpOnly: true, Secure: c.Request.TLS != nil, SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: c.Request.TLS != nil, SameSite: http.SameSiteLaxMode,
	})
}

func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}
