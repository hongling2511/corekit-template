// Package store keeps the data: the interfaces the services depend on and
// their implementations over the database. Package fake holds in-memory
// ones and package mock generated ones, both for tests.
package store

import (
	"context"

	"github.com/hongling2511/corekit-template/internal/model"
)

// UserStore persists users. The service depends on this interface;
// UserDBStore implements it over the database (MySQL or PostgreSQL),
// fake.UserStore in memory and mock.MockUserStore is generated from it.
//
//go:generate go tool mockgen -source=user.go -destination=mock/user.go -package=mock
type UserStore interface {
	// List returns every user in creation order.
	List(ctx context.Context) ([]model.User, error)
	// Get returns the user with id, or errcode.ErrUserNotFound.
	Get(ctx context.Context, id string) (model.User, error)
	// NameTaken reports whether a user is named name, as the database
	// compares names: MySQL by default ignores case.
	NameTaken(ctx context.Context, name string) (bool, error)
	// Create adds a user named name and returns it with its new ID.
	Create(ctx context.Context, name string) (model.User, error)
	// Update renames the user with u.ID, or returns errcode.ErrUserNotFound.
	Update(ctx context.Context, u model.User) error
	// Delete removes the user with id, or returns errcode.ErrUserNotFound.
	Delete(ctx context.Context, id string) error
}

// CredentialStore keeps users' password hashes, apart from UserStore so
// that no read of a user carries one. UserDBStore implements it.
type CredentialStore interface {
	// SetPasswordHash stores hash as the password hash of the user with
	// userID, or returns errcode.ErrUserNotFound.
	SetPasswordHash(ctx context.Context, userID, hash string) error
	// PasswordHash returns the password hash of the user with userID, ""
	// when it has none, or errcode.ErrUserNotFound.
	PasswordHash(ctx context.Context, userID string) (string, error)
}
