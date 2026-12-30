package service

import (
	"context"
	"errors"
	"time"

	"github.com/hongling2511/corekit-template/internal/errcode"
	"github.com/hongling2511/corekit-template/internal/model"
	"github.com/hongling2511/corekit-template/internal/store"
	"github.com/hongling2511/corekit/auth"
	"github.com/hongling2511/corekit/errx"
)

// CreateSecret is the input to SecretService.Create.
type CreateSecret struct {
	UserID string
	Name   string
}

// RenameSecret is the input to SecretService.Rename.
type RenameSecret struct {
	Name string
}

// SecretService manages secrets. Where one call takes several store calls,
// it runs them in one transaction. Its store.UserStore reads the database, not a
// cache, so the check that a secret's user exists is made in that
// transaction.
type SecretService struct {
	tx      Transactor
	users   store.UserStore
	secrets store.SecretStore
}

func NewSecretService(tx Transactor, users store.UserStore, secrets store.SecretStore) *SecretService {
	return &SecretService{tx: tx, users: users, secrets: secrets}
}

// List returns up to limit secrets in creation order, after the first
// offset, and how many there are in all.
func (s *SecretService) List(ctx context.Context, limit, offset int) ([]model.Secret, int, error) {
	return s.secrets.List(ctx, limit, offset)
}

// Get returns the secret with id, or errcode.ErrSecretNotFound.
func (s *SecretService) Get(ctx context.Context, id string) (model.Secret, error) {
	return s.secrets.Get(ctx, id)
}

// Create adds a secret to a user and returns it with its new ID and key,
// or returns errcode.ErrUserNotFound. A secret signs requests as its user, so an
// authenticated caller may create one only for themselves:
// errx.ErrPermissionDenied for anyone else, before anything is stored.
// Without authentication (no identity in ctx) the whole API is open, and
// so is this.
func (s *SecretService) Create(ctx context.Context, in CreateSecret) (model.Secret, error) {
	if id, ok := auth.IdentityFrom(ctx); ok && id.UserID != in.UserID {
		return model.Secret{}, errx.ErrPermissionDenied.Wrap(nil, "a secret for another user")
	}
	var created model.Secret
	err := s.tx.Transaction(ctx, func(ctx context.Context) error {
		if _, err := s.users.Get(ctx, in.UserID); err != nil {
			return err
		}
		var err error
		created, err = s.secrets.Create(ctx, in.UserID, in.Name)
		return err
	})
	if err != nil {
		return model.Secret{}, err
	}
	return created, nil
}

// Rename renames the secret with id and returns it, or errcode.ErrSecretNotFound.
func (s *SecretService) Rename(ctx context.Context, id string, in RenameSecret) (model.Secret, error) {
	var renamed model.Secret
	err := s.tx.Transaction(ctx, func(ctx context.Context) error {
		if err := s.secrets.Rename(ctx, id, in.Name); err != nil {
			return err
		}
		var err error
		renamed, err = s.secrets.Get(ctx, id)
		return err
	})
	if err != nil {
		return model.Secret{}, err
	}
	return renamed, nil
}

// Delete removes the secret with id, or returns errcode.ErrSecretNotFound.
func (s *SecretService) Delete(ctx context.Context, id string) error {
	return s.secrets.Delete(ctx, id)
}

// signingKeys finds the keys secrets sign requests with.
type signingKeys interface {
	// SigningKey returns the user and signing key of the secret with id,
	// or errcode.ErrSecretNotFound when there is none, it has expired by now or it
	// has no key.
	SigningKey(ctx context.Context, id string, now time.Time) (userID, key string, err error)
}

// APIKeys returns the auth.APIKeyLookup over keys: a secret that cannot
// sign is errx.ErrUnauthenticated, without saying why.
func APIKeys(keys signingKeys) auth.APIKeyLookup {
	return func(ctx context.Context, keyID string) (auth.APIKey, error) {
		userID, key, err := keys.SigningKey(ctx, keyID, time.Now())
		if errors.Is(err, errcode.ErrSecretNotFound) {
			return auth.APIKey{}, errx.ErrUnauthenticated.Wrap(nil, "unknown API key")
		}
		if err != nil {
			return auth.APIKey{}, err
		}
		return auth.APIKey{UserID: userID, Secret: []byte(key)}, nil
	}
}
