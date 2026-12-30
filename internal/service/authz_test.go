package service

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hongling2511/corekit-template/internal/errcode"
	"github.com/hongling2511/corekit-template/internal/model"
	"github.com/hongling2511/corekit/auth"
)

// fakeAuthzRuleStore is an in-memory store.AuthzRuleStore.
type fakeAuthzRuleStore struct {
	rules  []model.AuthzRule
	nextID int
}

func (s *fakeAuthzRuleStore) All(context.Context) ([]model.AuthzRule, error) {
	return slices.Clone(s.rules), nil
}

// List is not what the rules in force come from: it holds none back to page.
func (s *fakeAuthzRuleStore) List(context.Context, int, int) ([]model.AuthzRule, int, error) {
	return nil, 0, errors.New("not used by these tests")
}

func (s *fakeAuthzRuleStore) Create(_ context.Context, r model.AuthzRule) (model.AuthzRule, error) {
	s.nextID++
	r.ID = strconv.Itoa(s.nextID)
	s.rules = append(s.rules, r)
	return r, nil
}

func (s *fakeAuthzRuleStore) Delete(_ context.Context, id string) error {
	i := slices.IndexFunc(s.rules, func(r model.AuthzRule) bool { return r.ID == id })
	if i < 0 {
		return errcode.ErrAuthzRuleNotFound.Wrap(nil, "rule "+id)
	}
	s.rules = slices.Delete(s.rules, i, i+1)
	return nil
}

// failedCommit is a Transactor whose commit fails: it runs fn, and then
// rolls back the fake store to what it held before.
type failedCommit struct{ store *fakeAuthzRuleStore }

func (f failedCommit) Transaction(ctx context.Context, fn func(ctx context.Context) error) error {
	saved := slices.Clone(f.store.rules)
	if err := fn(ctx); err != nil {
		f.store.rules = saved
		return err
	}
	f.store.rules = saved
	return errors.New("commit failed")
}

func TestServiceKeepsTheRulesInForceWhenAChangeFailsToCommit(t *testing.T) {
	ctx := context.Background()
	store := &fakeAuthzRuleStore{}
	_, _ = store.Create(ctx, model.AuthzRule{Type: "p", Values: []string{"admin", "/*", "*"}})
	_, _ = store.Create(ctx, model.AuthzRule{Type: "g", Values: []string{"1", "admin"}})
	authorizer, err := auth.NewCasbin(ctx, auth.NewAuthzOptions())
	require.NoError(t, err)
	svc := NewAuthzService(failedCommit{store}, store, authorizer, nil)
	require.NoError(t, svc.Load(ctx))

	_, err = svc.Add(ctx, model.AuthzRule{Type: "g", Values: []string{"2", "admin"}})
	require.Error(t, err)
	err = svc.Delete(ctx, "2")
	require.Error(t, err)

	for user, want := range map[string]bool{"1": true, "2": false} {
		allowed, err := authorizer.Allow(ctx, user, "/users", "GET")
		require.NoError(t, err)
		assert.Equal(t, want, allowed, "user %s", user)
	}
}

// probedCommit is a Transactor that, once fn succeeds and before the
// commit, runs probe: what a request racing the commit would see.
type probedCommit struct{ probe func() }

func (p probedCommit) Transaction(ctx context.Context, fn func(ctx context.Context) error) error {
	if err := fn(ctx); err != nil {
		return err
	}
	p.probe()
	return nil
}

func TestServicePublishesAChangeOnlyOnceItCommits(t *testing.T) {
	ctx := context.Background()
	store := &fakeAuthzRuleStore{}
	_, _ = store.Create(ctx, model.AuthzRule{Type: "p", Values: []string{"admin", "/*", "*"}})
	authorizer, err := auth.NewCasbin(ctx, auth.NewAuthzOptions())
	require.NoError(t, err)
	isAdmin := func() bool {
		ok, err := authorizer.Allow(ctx, "2", "/users", "GET")
		require.NoError(t, err)
		return ok
	}
	var beforeCommit bool
	svc := NewAuthzService(probedCommit{probe: func() { beforeCommit = isAdmin() }}, store, authorizer, nil)
	require.NoError(t, svc.Load(ctx))

	_, err = svc.Add(ctx, model.AuthzRule{Type: "g", Values: []string{"2", "admin"}})
	require.NoError(t, err)

	assert.False(t, beforeCommit, "the uncommitted grant was in force")
	assert.True(t, isAdmin(), "the committed grant is in force")
}
