package handler

import (
	"slices"

	"github.com/gin-gonic/gin"

	"github.com/hongling2511/corekit-template/internal/model"
	"github.com/hongling2511/corekit-template/internal/service"
	"github.com/hongling2511/corekit/auth"
	"github.com/hongling2511/corekit/httpx"
	"github.com/hongling2511/corekit/middleware"
)

// Authorize is the optional middleware "authz": after auth, it lets a
// request through only when a allows its user the request's method (the
// action) on its path (the object). The routes in public, which auth also
// lets through, and requests that match no route (answered 404) pass
// unchecked.
func Authorize(a auth.Authorizer, public []string, fail middleware.FailFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		if route := c.FullPath(); route == "" || slices.Contains(public, route) {
			c.Next()
			return
		}
		if err := auth.Authorize(c.Request.Context(), a, c.Request.URL.Path, c.Request.Method); err != nil {
			fail(c, err)
			return
		}
		c.Next()
	}
}

// manageObject and manageAction are the permission the rule management
// routes require besides that of their path: an object no path matches, so
// a rule that grants a role every path does not grant it. The seeded admin
// role holds it.
const (
	manageObject = "authz:rules"
	manageAction = "manage"
)

// AuthzHandler manages the authorization rules; only users the authorizer
// grants manageAction on manageObject may call it.
type AuthzHandler struct {
	svc        *service.AuthzService
	authorizer auth.Authorizer
	fail       middleware.FailFunc
}

// NewAuthzHandler returns the handler over what it is given.
func NewAuthzHandler(svc *service.AuthzService, authorizer auth.Authorizer, fail middleware.FailFunc) *AuthzHandler {
	return &AuthzHandler{svc: svc, authorizer: authorizer, fail: fail}
}

// Routes adds the routes to r.
func (h *AuthzHandler) Routes(r gin.IRouter) {
	g := r.Group("/authz/rules", h.requireManage)
	g.GET("", h.list)
	g.POST("", h.create)
	g.DELETE("/:id", h.delete)
}

// requireManage lets through only users granted the management permission.
func (h *AuthzHandler) requireManage(c *gin.Context) {
	if err := auth.Authorize(c.Request.Context(), h.authorizer, manageObject, manageAction); err != nil {
		h.fail(c, err)
		return
	}
	c.Next()
}

// list answers a page of the rules.
//
//	@Summary		List the authorization rules
//	@Description	A page of them, in creation order.
//	@ID				listAuthzRules
//	@Tags			authorization
//	@Produce		json
//	@Param			page		query	int	false	"counts from 1"				minimum(1)	default(1)
//	@Param			page_size	query	int	false	"the most items in a page"	minimum(1)	maximum(100)	default(20)
//	@Security		Bearer
//	@Success		200		{object}	Envelope{data=object{items=[]model.AuthzRule,total=int}}
//	@Failure		400		{object}	Failure	"100002 invalid request parameters"
//	@Failure		401		{object}	Failure	"100003 unauthenticated"
//	@Failure		403		{object}	Failure	"100004 permission denied"
//	@Failure		default	{object}	Failure	"any other failure"
//	@Router			/authz/rules [get]
func (h *AuthzHandler) list(c *gin.Context) {
	page, err := httpx.BindPage(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	rules, total, err := h.svc.List(c.Request.Context(), page.Limit(), page.Offset())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.List(c, rules, total)
}

// authzRuleRequest has the limits of the columns of authz_rules.
type authzRuleRequest struct {
	Type   string   `json:"type" binding:"required,max=16"`
	Values []string `json:"values" binding:"required,min=1,max=3,dive,required,max=255"`
} //	@name	CreateAuthzRuleRequest

// create adds a rule.
//
//	@Summary	Add an authorization rule
//	@ID			createAuthzRule
//	@Tags		authorization
//	@Accept		json
//	@Produce	json
//	@Param		body	body	authzRuleRequest	true	"Add an authorization rule"
//	@Security	Bearer
//	@Success	200		{object}	Envelope{data=model.AuthzRule}
//	@Failure	400		{object}	Failure	"100002 invalid request parameters"
//	@Failure	401		{object}	Failure	"100003 unauthenticated"
//	@Failure	403		{object}	Failure	"100004 permission denied"
//	@Failure	default	{object}	Failure	"any other failure"
//	@Router		/authz/rules [post]
func (h *AuthzHandler) create(c *gin.Context) {
	var req authzRuleRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	rule, err := h.svc.Add(c.Request.Context(), model.AuthzRule{Type: req.Type, Values: req.Values})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, rule)
}

// delete removes a rule.
//
//	@Summary	Delete an authorization rule
//	@ID			deleteAuthzRule
//	@Tags		authorization
//	@Produce	json
//	@Param		id	path	string	true	"rule ID"
//	@Security	Bearer
//	@Success	200		{object}	Envelope{data=object}	"data is null"
//	@Failure	401		{object}	Failure					"100003 unauthenticated"
//	@Failure	403		{object}	Failure					"100004 permission denied"
//	@Failure	404		{object}	Failure					"110003 authorization rule not found"
//	@Failure	default	{object}	Failure					"any other failure"
//	@Router		/authz/rules/{id} [delete]
func (h *AuthzHandler) delete(c *gin.Context) {
	if err := h.svc.Delete(c.Request.Context(), c.Param("id")); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}
