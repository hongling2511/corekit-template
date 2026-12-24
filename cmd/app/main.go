// Command app is the service's one binary; the subcommand picks the role
// it runs in: serve, worker, cron, or a one-off such as migrate.
package main

import (
	"context"
	"os"

	"github.com/hongling2511/corekit-template/internal/bootstrap"
)

func main() {
	os.Exit(bootstrap.New().Run(context.Background(), os.Args[1:]))
}
