package store

import (
	"context"

	"github.com/hongling2511/corekit-template/internal/model"
)

// SecretStore persists secrets. SecretDBStore implements it over the
// database, fake.SecretStore in memory. A user's secrets go with the user.
type SecretStore interface {
	// List returns every secret in creation order.
	List(ctx context.Context) ([]model.Secret, error)
	// Get returns the secret with id, or errcode.ErrSecretNotFound.
	Get(ctx context.Context, id string) (model.Secret, error)
	// Create adds a secret named name to the user with userID and returns
	// it with its new ID, or returns errcode.ErrUserNotFound.
	Create(ctx context.Context, userID, name string) (model.Secret, error)
	// Rename renames the secret with id, or returns errcode.ErrSecretNotFound.
	Rename(ctx context.Context, id, name string) error
	// Delete removes the secret with id, or returns errcode.ErrSecretNotFound.
	Delete(ctx context.Context, id string) error
}
