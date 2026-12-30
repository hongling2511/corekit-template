package main_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hongling2511/corekit-template/sdk"
)

// Another program's use of the Go SDK: log in, then manage users.
func TestTheSDK(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	e := newEnv(t)
	root := e.createUser(t, "root", "root password")
	e.exec(t, "INSERT INTO authz_rules (type, v0, v1) VALUES ('g', ?, 'admin')", root)
	api := e.start(t, "serve", "--middleware.enabled=auth,authz")
	base := "http://" + waitMsg(t, api, "http server listening").String("addr")
	fails := func(err error, status, code int) {
		t.Helper()
		var e *sdk.Error
		require.ErrorAs(t, err, &e)
		assert.Equal(t, status, e.HTTPStatus)
		assert.Equal(t, code, e.Code)
		assert.NotEmpty(t, e.TraceID)
	}

	anonymous, err := sdk.New(base)
	require.NoError(t, err)
	_, err = anonymous.ListUsersWithResponse(ctx, nil)
	fails(err, http.StatusUnauthorized, 100003)
	token, err := anonymous.LoginWithResponse(ctx, sdk.LoginRequest{UserId: root, Password: "root password"})
	require.NoError(t, err)
	c, err := sdk.New(base, sdk.WithToken(token.JSON200.Data.Token))
	require.NoError(t, err)

	created, err := c.CreateUserWithResponse(ctx, sdk.CreateUserRequest{Name: "ada"})
	require.NoError(t, err)
	ada := created.JSON200.Data
	_, err = c.CreateUserWithResponse(ctx, sdk.CreateUserRequest{Name: "ADA"})
	fails(err, http.StatusConflict, 110004)
	updated, err := c.UpdateUserWithResponse(ctx, ada.Id, sdk.UpdateUserRequest{Name: "ada lovelace"})
	require.NoError(t, err)
	assert.Equal(t, "ada lovelace", updated.JSON200.Data.Name)
	got, err := c.GetUserWithResponse(ctx, ada.Id)
	require.NoError(t, err)
	assert.Equal(t, sdk.User{Id: ada.Id, Name: "ada lovelace"}, got.JSON200.Data)
	page, size := 2, 1
	list, err := c.ListUsersWithResponse(ctx, &sdk.ListUsersParams{Page: &page, PageSize: &size})
	require.NoError(t, err)
	assert.Equal(t, []sdk.User{got.JSON200.Data}, list.JSON200.Data.Items)
	assert.Equal(t, 2, list.JSON200.Data.Total)
	_, err = c.DeleteUserWithResponse(ctx, ada.Id)
	require.NoError(t, err)
	_, err = c.GetUserWithResponse(ctx, ada.Id)
	fails(err, http.StatusNotFound, 110001)
	stop(t, api)
}
