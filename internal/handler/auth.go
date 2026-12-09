package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type authRequest struct {
	APIKey    string `json:"api_key"`
	APISecret string `json:"api_secret"`
}

type authResponse struct {
	Token string `json:"token"`
	Role  string `json:"role"`
	ID    string `json:"id"`
}

// Login POST /api/v1/auth/token  （PRD 6.5）
func (h *Handlers) Login(c *gin.Context) {
	var req authRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	token, role, id, err := h.svc.Login(c.Request.Context(), req.APIKey, req.APISecret)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}
	c.JSON(http.StatusOK, authResponse{Token: token, Role: string(role), ID: id})
}
