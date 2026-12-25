package store

import (
	"context"

	"github.com/hongling2511/corekit-template/internal/model"
)

// AuthzRuleStore keeps the authorization rules.
type AuthzRuleStore interface {
	List(ctx context.Context) ([]model.AuthzRule, error)
	Create(ctx context.Context, r model.AuthzRule) (model.AuthzRule, error)
	// Delete deletes the rule id names; one that does not exist is
	// errcode.ErrAuthzRuleNotFound.
	Delete(ctx context.Context, id string) error
}
