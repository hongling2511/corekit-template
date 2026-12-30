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
	// List returns up to limit users in creation order, after the first
	// offset, and how many there are in all.
	List(ctx context.Context, limit, offset int) (users []model.User, total int, err error)
	// Get returns the user with id, or errcode.ErrUserNotFound.
	Get(ctx context.Context, id string) (model.User, error)
	// Create adds a user named name and returns it with its new ID, or
	// returns errcode.ErrUserNameTaken when another has that name, ignoring
	// case.
	Create(ctx context.Context, name string) (model.User, error)
	// Update renames the user with u.ID, or returns errcode.ErrUserNotFound,
	// or errcode.ErrUserNameTaken as Create does.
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
