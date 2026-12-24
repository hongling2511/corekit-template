package store

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/hongling2511/corekit/testkit"
)

// dbServer is a database server in a container.
type dbServer interface {
	NewDatabase(ctx context.Context, t testing.TB) string
	Terminate(ctx context.Context) error
}

// dbServers are the servers the tests share, started on first use, each
// test on a database of its own.
var dbServers = map[string]*testkit.Shared[dbServer]{
	"mysql":    testkit.NewShared(func(ctx context.Context) (dbServer, error) { return testkit.StartMySQL(ctx) }),
	"postgres": testkit.NewShared(func(ctx context.Context) (dbServer, error) { return testkit.StartPostgres(ctx) }),
}

func TestMain(m *testing.M) {
	code := m.Run()
	for name, s := range dbServers {
		if err := s.Terminate(context.Background()); err != nil {
			fmt.Fprintf(os.Stderr, "terminate the %s server: %v\n", name, err)
		}
	}
	os.Exit(code)
}
