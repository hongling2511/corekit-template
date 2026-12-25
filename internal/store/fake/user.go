// Package fake holds in-memory stores for unit tests. They behave like the
// database ones, without transactions.
package fake

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/hongling2511/corekit-template/internal/errcode"
	"github.com/hongling2511/corekit-template/internal/model"
)

// UserStore is the store.UserStore in memory, for the service's unit tests.
// It behaves like store.UserDBStore: creation order, sequential IDs,
// errcode.ErrUserNotFound for an ID it does not hold,
// errcode.ErrUserNameTaken for a name it holds, ignoring case.
type UserStore struct {
	mu     sync.Mutex
	users  []model.User
	hashes map[string]string // password hashes by user ID; it is also the store.CredentialStore
	nextID int
}

func NewUserStore() *UserStore { return &UserStore{nextID: 1, hashes: map[string]string{}} }

func (s *UserStore) List(ctx context.Context, limit, offset int) ([]model.User, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return page(s.users, limit, offset), len(s.users), nil
}

func (s *UserStore) Get(ctx context.Context, id string) (model.User, error) {
	if err := ctx.Err(); err != nil {
		return model.User{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.index(id)
	if i < 0 {
		return model.User{}, errcode.ErrUserNotFound.Wrap(nil, "user "+id)
	}
	return s.users[i], nil
}

func (s *UserStore) Create(ctx context.Context, name string) (model.User, error) {
	if err := ctx.Err(); err != nil {
		return model.User{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.taken(name, "") {
		return model.User{}, errcode.ErrUserNameTaken.Wrap(nil, "create user")
	}
	u := model.User{ID: strconv.Itoa(s.nextID), Name: name}
	s.nextID++
	s.users = append(s.users, u)
	return u, nil
}

func (s *UserStore) Update(ctx context.Context, u model.User) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.index(u.ID)
	if i < 0 {
		return errcode.ErrUserNotFound.Wrap(nil, "user "+u.ID)
	}
	if s.taken(u.Name, u.ID) {
		return errcode.ErrUserNameTaken.Wrap(nil, "update user "+u.ID)
	}
	s.users[i] = u
	return nil
}

func (s *UserStore) Delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.index(id)
	if i < 0 {
		return errcode.ErrUserNotFound.Wrap(nil, "user "+id)
	}
	s.users = slices.Delete(s.users, i, i+1)
	return nil
}

// taken reports whether a user other than the one with id has name, ignoring case.
func (s *UserStore) taken(name, id string) bool {
	return slices.ContainsFunc(s.users, func(u model.User) bool {
		return u.ID != id && strings.EqualFold(u.Name, name)
	})
}

func (s *UserStore) index(id string) int {
	return slices.IndexFunc(s.users, func(u model.User) bool { return u.ID == id })
}

func (s *UserStore) SetPasswordHash(ctx context.Context, userID, hash string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index(userID) < 0 {
		return errcode.ErrUserNotFound.Wrap(nil, "user "+userID)
	}
	s.hashes[userID] = hash
	return nil
}

func (s *UserStore) PasswordHash(ctx context.Context, userID string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index(userID) < 0 {
		return "", errcode.ErrUserNotFound.Wrap(nil, "user "+userID)
	}
	return s.hashes[userID], nil
}

// page returns a copy of up to limit items, after the first offset.
func page[T any](items []T, limit, offset int) []T {
	items = items[min(offset, len(items)):]
	return slices.Clone(items[:min(limit, len(items))])
}
