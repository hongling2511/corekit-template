package fake

import (
	"context"
	"slices"
	"strconv"
	"sync"

	"github.com/hongling2511/corekit-template/internal/errcode"
	"github.com/hongling2511/corekit-template/internal/model"
)

// SecretStore is the store.SecretStore in memory, for the services' unit
// tests. It behaves like store.SecretDBStore: creation order, sequential IDs,
// errcode.ErrSecretNotFound for an ID it does not hold.
type SecretStore struct {
	mu      sync.Mutex
	secrets []model.Secret
	nextID  int
}

func NewSecretStore() *SecretStore { return &SecretStore{nextID: 1} }

func (s *SecretStore) List(ctx context.Context, limit, offset int) ([]model.Secret, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return page(s.secrets, limit, offset), len(s.secrets), nil
}

func (s *SecretStore) Get(ctx context.Context, id string) (model.Secret, error) {
	if err := ctx.Err(); err != nil {
		return model.Secret{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.index(id)
	if i < 0 {
		return model.Secret{}, errcode.ErrSecretNotFound.Wrap(nil, "secret "+id)
	}
	return s.secrets[i], nil
}

func (s *SecretStore) Create(ctx context.Context, userID, name string) (model.Secret, error) {
	if err := ctx.Err(); err != nil {
		return model.Secret{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sec := model.Secret{ID: strconv.Itoa(s.nextID), UserID: userID, Name: name}
	s.nextID++
	s.secrets = append(s.secrets, sec)
	return sec, nil
}

func (s *SecretStore) Rename(ctx context.Context, id, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.index(id)
	if i < 0 {
		return errcode.ErrSecretNotFound.Wrap(nil, "secret "+id)
	}
	s.secrets[i].Name = name
	return nil
}

func (s *SecretStore) Delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.index(id)
	if i < 0 {
		return errcode.ErrSecretNotFound.Wrap(nil, "secret "+id)
	}
	s.secrets = slices.Delete(s.secrets, i, i+1)
	return nil
}

func (s *SecretStore) index(id string) int {
	return slices.IndexFunc(s.secrets, func(sec model.Secret) bool { return sec.ID == id })
}
