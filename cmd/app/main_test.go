package main_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	_ "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hongling2511/corekit/testkit"
)

// The end-to-end tests run the binary as an operator does, against a real
// MySQL and Redis in containers.

const jwtKey = "test-signing-key-0123456789abcdef"

var (
	binaries testkit.Binaries
	mysql    = testkit.NewShared(testkit.StartMySQL)
)

func TestMain(m *testing.M) {
	code := m.Run()
	if err := mysql.Terminate(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "terminate MySQL:", err)
	}
	_ = binaries.Close(context.Background())
	os.Exit(code)
}

// env is one deployment: a migrated database and a Redis.
type env struct {
	dsn  string
	vars []string // the environment of every process
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dsn := mysql.Get(t.Context(), t).NewDatabase(t.Context(), t)
	e := &env{dsn: dsn, vars: []string{
		"APP_DB_DSN=" + dsn,
		"APP_REDIS_ADDR=" + testkit.StartRedis(t.Context(), t).Addr(),
		"APP_AUTH_JWT_KEY=" + jwtKey,
		"APP_HTTP_ADDR=127.0.0.1:0",
		"APP_ADMIN_ADDR=127.0.0.1:0",
	}}
	e.run(t, nil, "migrate")
	return e
}

// run runs a one-off command to its end, which must succeed.
func (e *env) run(t *testing.T, vars []string, args ...string) testkit.Result {
	t.Helper()
	r := testkit.Run(t.Context(), t, binaries.Build(t.Context(), t, "."), append(vars, e.vars...), args...)
	require.Equal(t, 0, r.Code, "%v: %s", args, r.Stderr)
	return r
}

// start starts a long-running role; stop ends it.
func (e *env) start(t *testing.T, args ...string) *testkit.Process {
	t.Helper()
	return testkit.Start(t.Context(), t, binaries.Build(t.Context(), t, "."), e.vars, args...)
}

func stop(t *testing.T, p *testkit.Process) {
	t.Helper()
	require.NoError(t, p.Signal(t.Context(), syscall.SIGTERM))
	require.Equal(t, 0, p.Exit(t.Context(), t), p.Stderr())
}

func (e *env) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	db, err := sql.Open("mysql", e.dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.ExecContext(t.Context(), query, args...)
	require.NoError(t, err)
}

// createUser creates a user with create-user and returns its ID.
func (e *env) createUser(t *testing.T, name, password string) string {
	t.Helper()
	r := e.run(t, []string{"APP_USER_PASSWORD=" + password}, "create-user", "--name="+name)
	for line := range strings.Lines(r.Stdout) {
		var l struct{ Msg, ID string }
		if json.Unmarshal([]byte(line), &l) == nil && l.Msg == "user created" {
			return l.ID
		}
	}
	t.Fatalf("no user created: %s", r.Stdout)
	return ""
}

func waitMsg(t *testing.T, p *testkit.Process, msg string) testkit.Line {
	t.Helper()
	return p.WaitFor(t.Context(), t, func(l testkit.Line) bool { return l.String("msg") == msg })
}

type item struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Token string `json:"token"`
	Key   string `json:"key"`
}

func TestTheAPIAndTheWorker(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	root, ada := e.createUser(t, "root", "root password"), e.createUser(t, "ada", "ada password")
	for i := range 30 { // the grants below are past the first page of rules
		e.exec(t, "INSERT INTO authz_rules (type, v0, v1) VALUES ('g', ?, 'member')", fmt.Sprintf("nobody %d", i))
	}
	e.exec(t, "INSERT INTO authz_rules (type, v0, v1) VALUES ('g', ?, 'admin'), ('g', ?, 'member')", root, ada)
	worker := e.start(t, "worker")
	api := e.start(t, "serve", "--middleware.enabled=auth,authz")
	base := "http://" + waitMsg(t, api, "http server listening").String("addr")

	// do sends a request as the user token belongs to, which must succeed.
	do := func(token, method, path, body string) item {
		t.Helper()
		var header []string
		if token != "" {
			header = []string{"Authorization", "Bearer " + token}
		}
		var i item
		require.True(t, testkit.AssertOK(t, testkit.Do(t.Context(), t, method, base+path, body, header...), &i))
		return i
	}
	login := func(id, password string) string {
		t.Helper()
		return do("", http.MethodPost, "/login", `{"user_id": "`+id+`", "password": "`+password+`"}`).Token
	}
	admin, member := login(root, "root password"), login(ada, "ada password")

	// Users.
	bob := do(admin, http.MethodPost, "/users", `{"name": "bob"}`)
	assert.Equal(t, "robert", do(admin, http.MethodPut, "/users/"+bob.ID, `{"name": "robert"}`).Name)
	assert.Equal(t, "robert", do(member, http.MethodGet, "/users/"+bob.ID, "").Name)
	assert.Equal(t, "ada", do(member, http.MethodGet, "/me", "").Name)

	send := func(method, path, body string) testkit.Response {
		t.Helper()
		return testkit.Do(t.Context(), t, method, base+path, body, "Authorization", "Bearer "+admin)
	}
	testkit.AssertFail(t, send(http.MethodPost, "/users", `{"name": "Robert"}`), http.StatusConflict, 110004, "user name already exists")
	testkit.AssertFail(t, send(http.MethodPut, "/users/"+bob.ID, `{"name": "ADA"}`), http.StatusConflict, 110004, "user name already exists")

	// Lists answer a page and the total.
	for path, total := range map[string]int{"/users": 3, "/secrets": 3, "/authz/rules": 37, "/tasks/dead": 0} {
		var page struct {
			Items []item
			Total int
		}
		require.True(t, testkit.AssertOK(t, send(http.MethodGet, path+"?page=2&page_size=2", ""), &page), path)
		assert.Len(t, page.Items, min(max(total-2, 0), 2), path)
		assert.Equal(t, total, page.Total, path)
		testkit.AssertFail(t, send(http.MethodGet, path+"?page_size=101", ""), http.StatusBadRequest, 100002, "invalid request parameters")
	}

	// Roles: a member may not delete; nobody may without logging in.
	del := testkit.Do(t.Context(), t, http.MethodDelete, base+"/users/"+bob.ID, "", "Authorization", "Bearer "+member)
	testkit.AssertFail(t, del, http.StatusForbidden, 100004, "permission denied")
	testkit.AssertFail(t, testkit.Do(t.Context(), t, http.MethodGet, base+"/users", ""), http.StatusUnauthorized, 100003, "unauthenticated")

	// Secrets.
	secret := do(admin, http.MethodPost, "/secrets", `{"user_id": "`+root+`", "name": "ci"}`)
	assert.NotEmpty(t, secret.Key)
	assert.Equal(t, "deploy", do(admin, http.MethodPut, "/secrets/"+secret.ID, `{"name": "deploy"}`).Name)
	do(admin, http.MethodDelete, "/secrets/"+secret.ID, "")
	gone := testkit.Do(t.Context(), t, http.MethodGet, base+"/secrets/"+secret.ID, "", "Authorization", "Bearer "+admin)
	testkit.AssertFail(t, gone, http.StatusNotFound, 110002, "secret not found")

	// The task a request queues runs in the worker, in the request's trace.
	queued := testkit.Do(t.Context(), t, http.MethodPost, base+"/users/"+bob.ID+"/welcome", "", "Authorization", "Bearer "+admin)
	testkit.AssertOK(t, queued, nil)
	sent := waitMsg(t, worker, "welcome message sent")
	assert.Equal(t, "robert", sent.String("name"))
	assert.Equal(t, queued.Body.TraceID, sent.String("trace_id"))

	do(admin, http.MethodDelete, "/users/"+bob.ID, "")
	stop(t, api)
	stop(t, worker)
}

func TestTheSchedulerDeletesExpiredSecrets(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ada := e.createUser(t, "ada", "ada password") // with an initial secret, which never expires
	e.exec(t, "INSERT INTO secrets (user_id, name, expires_at) VALUES (?, 'old', '2020-01-01')", ada)
	config := filepath.Join(t.TempDir(), "app.yaml")
	require.NoError(t, os.WriteFile(config, []byte("cron: {jobs: {cleanup_expired_secrets: {spec: '* * * * * *'}}}\n"), 0o600))

	p := e.start(t, "cron", "--config="+config)

	deleted := waitMsg(t, p, "expired secrets deleted")
	assert.EqualValues(t, 1, deleted.Fields["count"])
	stop(t, p)
}

func TestTheConfigurationFilesAreValid(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("../../configs/*.yaml")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, f := range files {
		abs, err := filepath.Abs(f)
		require.NoError(t, err)
		// The secrets a deployment sets; config print redacts them.
		r := testkit.Run(t.Context(), t, binaries.Build(t.Context(), t, "."), []string{"APP_AUTH_JWT_KEY=" + jwtKey}, "config", "print", "-c", abs)

		assert.Equal(t, 0, r.Code, "%s: %s", f, r.Stderr)
		assert.NotContains(t, r.Stdout, jwtKey, f)
	}
}

func TestVersionAndErrorCodes(t *testing.T) {
	t.Parallel()
	bin := binaries.Build(t.Context(), t, ".")
	assert.Contains(t, testkit.Run(t.Context(), t, bin, nil, "version").Stdout, "version: ")

	want, err := os.ReadFile("../../docs/errcodes.md")
	require.NoError(t, err)
	assert.Equal(t, string(want), testkit.Run(t.Context(), t, bin, nil, "errcodes").Stdout, "stale: run make gen")
}
