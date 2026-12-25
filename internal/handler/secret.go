package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/hongling2511/corekit-template/internal/service"
	"github.com/hongling2511/corekit/httpx"
)

// SecretHandler adapts HTTP to the secret service; gin.Context stops here.
type SecretHandler struct {
	svc *service.SecretService
}

// NewSecretHandler returns the handler over what it is given.
func NewSecretHandler(svc *service.SecretService) *SecretHandler {
	return &SecretHandler{svc: svc}
}

// Routes adds the routes to r.
func (h *SecretHandler) Routes(r gin.IRouter) {
	r.GET("/secrets", h.list)
	r.GET("/secrets/:id", h.get)
	r.POST("/secrets", h.create)
	r.PUT("/secrets/:id", h.rename)
	r.DELETE("/secrets/:id", h.delete)
}

func (h *SecretHandler) list(c *gin.Context) {
	page, err := httpx.BindPage(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	secrets, total, err := h.svc.List(c.Request.Context(), page.Limit(), page.Offset())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.List(c, secrets, total)
}

func (h *SecretHandler) get(c *gin.Context) {
	secret, err := h.svc.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, secret)
}

type createSecretRequest struct {
	UserID string `json:"user_id" binding:"required"`
	Name   string `json:"name" binding:"required,max=255"` // the secrets.name column holds 255 characters
}

func (h *SecretHandler) create(c *gin.Context) {
	var req createSecretRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	secret, err := h.svc.Create(c.Request.Context(), service.CreateSecret(req))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, secret)
}

type renameSecretRequest struct {
	Name string `json:"name" binding:"required,max=255"`
}

func (h *SecretHandler) rename(c *gin.Context) {
	var req renameSecretRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	secret, err := h.svc.Rename(c.Request.Context(), c.Param("id"), service.RenameSecret(req))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, secret)
}

func (h *SecretHandler) delete(c *gin.Context) {
	if err := h.svc.Delete(c.Request.Context(), c.Param("id")); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
