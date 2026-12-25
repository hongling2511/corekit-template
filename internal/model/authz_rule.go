package model

// AuthzRule is an authorization rule: a policy line of the model, such as
// a permission (type p: role, object, action) or a role grant (type g:
// user ID, role) in the built-in RBAC model.
type AuthzRule struct {
	ID     string   `json:"id"`
	Type   string   `json:"type"`
	Values []string `json:"values"`
} //	@name	AuthzRule
