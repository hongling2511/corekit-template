package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hongling2511/corekit-template/internal/errcode"
	"github.com/hongling2511/corekit-template/internal/model"
	"github.com/hongling2511/corekit-template/internal/store/fake"
	"github.com/hongling2511/corekit/errx"
)

// The service's unit tests run on the in-memory fake stores: no database.

func TestSecretServiceManagesAUsersSecrets(t *testing.T) {
	users := fake.NewUserStore()
	svc := NewSecretService(noTx{}, users, fake.NewSecretStore())
	ctx := context.Background()
	ada, err := users.Create(ctx, "ada")
	require.NoError(t, err)

	ci, err := svc.Create(ctx, CreateSecret{UserID: ada.ID, Name: "ci"})
	require.NoError(t, err)
	renamed, err := svc.Rename(ctx, ci.ID, RenameSecret{Name: "ci deploy"})
	require.NoError(t, err)

	assert.Equal(t, model.Secret{ID: ci.ID, UserID: ada.ID, Name: "ci deploy"}, renamed)
	listed, total, err := svc.List(ctx, 20, 0)
	require.NoError(t, err)
	assert.Equal(t, []model.Secret{renamed}, listed)
	assert.Equal(t, 1, total)
	require.NoError(t, svc.Delete(ctx, ci.ID))
	_, err = svc.Get(ctx, ci.ID)
	assert.ErrorIs(t, err, errcode.ErrSecretNotFound)
}

func TestSecretServiceRefusesASecretForAMissingUser(t *testing.T) {
	secrets := fake.NewSecretStore()
	ctx := context.Background()

	_, err := NewSecretService(noTx{}, fake.NewUserStore(), secrets).Create(ctx, CreateSecret{UserID: "42", Name: "ci"})

	assert.Equal(t, errcode.ErrUserNotFound, errx.Translate(err))
	got, _, err := secrets.List(ctx, 20, 0)
	require.NoError(t, err)
	assert.Empty(t, got)
}
