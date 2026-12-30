package store

import (
	"context"

	"github.com/hongling2511/corekit-template/internal/model"
)

// AuthzRuleStore keeps the authorization rules.
type AuthzRuleStore interface {
	// All returns every rule in creation order: what authorization
	// evaluates, which one page would cut short.
	All(ctx context.Context) ([]model.AuthzRule, error)
	// List returns up to limit rules in creation order, after the first
	// offset, and how many there are in all.
	List(ctx context.Context, limit, offset int) (rules []model.AuthzRule, total int, err error)
	Create(ctx context.Context, r model.AuthzRule) (model.AuthzRule, error)
	// Delete deletes the rule id names; one that does not exist is
	// errcode.ErrAuthzRuleNotFound.
	Delete(ctx context.Context, id string) error
}
