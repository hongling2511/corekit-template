// Package handler adapts HTTP to the services: it binds requests, calls a
// service and answers through httpx, which gives every answer the same
// envelope. gin.Context stops here.
package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/hongling2511/corekit-template/internal/service"
	"github.com/hongling2511/corekit/httpx"
)

// UserHandler adapts HTTP to the user service; gin.Context stops here.
type UserHandler struct {
	svc *service.UserService
}

// NewUserHandler returns the handler over what it is given.
func NewUserHandler(svc *service.UserService) *UserHandler {
	return &UserHandler{svc: svc}
}

// Routes adds the routes to r.
func (h *UserHandler) Routes(r gin.IRouter) {
	r.GET("/users", h.list)
	r.GET("/users/:id", h.get)
	r.POST("/users", h.create)
	r.PUT("/users/:id", h.update)
	r.DELETE("/users/:id", h.delete)
	r.GET("/me", h.me)
}

func (h *UserHandler) list(c *gin.Context) {
	page, err := httpx.BindPage(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	users, total, err := h.svc.List(c.Request.Context(), page.Limit(), page.Offset())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.List(c, users, total)
}

func (h *UserHandler) get(c *gin.Context) {
	user, err := h.svc.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, user)
}

type userRequest struct {
	Name string `json:"name" binding:"required,max=255"` // the users.name column holds 255 characters
}

type createUserRequest struct {
	Name     string `json:"name"` // the service checks both, for every caller
	Password string `json:"password"`
}

func (h *UserHandler) create(c *gin.Context) {
	var req createUserRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	user, err := h.svc.Create(c.Request.Context(), service.CreateUser(req))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, user)
}

func (h *UserHandler) update(c *gin.Context) {
	var req userRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	user, err := h.svc.Update(c.Request.Context(), c.Param("id"), service.UpdateUser(req))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, user)
}

func (h *UserHandler) delete(c *gin.Context) {
	if err := h.svc.Delete(c.Request.Context(), c.Param("id")); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (h *UserHandler) me(c *gin.Context) {
	user, err := h.svc.Me(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, user)
}
