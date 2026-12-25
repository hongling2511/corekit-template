package bootstrap

import (
	"context"
	"errors"

	"github.com/hongling2511/corekit-template/internal/job"
	"github.com/hongling2511/corekit-template/internal/store"
	"github.com/hongling2511/corekit/app"
	"github.com/hongling2511/corekit/cron"
	"github.com/hongling2511/corekit/db"
	"github.com/hongling2511/corekit/obs"
	"github.com/hongling2511/corekit/redisx"
)

// CronCommand runs the scheduled jobs: the tracer, the management server and
// the scheduler, stopped in reverse order like serve's components.
func CronCommand(opts *Options) app.Command {
	return app.Command{
		Name:  "cron",
		Short: "Run the scheduled jobs until SIGINT or SIGTERM",
		Run: func(ctx context.Context) error {
			if opts.Redis.Addr == "" {
				return errors.New("redis.addr: must be set for cron, whose job claims live in Redis")
			}
			tracer, err := obs.NewTracer(ctx, &opts.Tracing, Name)
			if err != nil {
				return err
			}
			database, err := db.Open(ctx, &opts.DB, tracer)
			if err != nil {
				return err
			}
			// The scheduler and the readiness check share the process's one client.
			client := redisx.New(&opts.Redis, tracer)
			metrics := obs.NewMetrics()
			scheduler, err := newScheduler(opts, client, tracer, metrics, db.NewTxManager(database))
			if err != nil {
				return err
			}
			admin := obs.NewAdmin(&opts.Admin, metrics)
			admin.AddReadinessCheck("db", func(ctx context.Context) error { return db.Ping(ctx, database) })
			admin.AddReadinessCheck("redis", func(ctx context.Context) error { return redisx.Ping(ctx, client) })
			if err := app.RunComponents(ctx, opts.Shutdown.Timeout, tracer, admin, scheduler); err != nil {
				// The connections go with the process: a run given up at the
				// timeout may still be using them.
				return err
			}
			_ = client.Close() // the scheduler has stopped
			return db.Close(context.WithoutCancel(ctx), database)
		},
	}
}

// registerJobs registers the program's jobs, by name and cron expression, on
// jobs; newScheduler gives their functions. It runs before the
// configuration loads, so that validation knows the names.
func registerJobs(jobs *cron.Registry) {
	jobs.Register("cleanup_expired_secrets", "0 * * * *")
}

// newScheduler returns the scheduler of the program's jobs, each run by the
// function given here.
func newScheduler(opts *Options, client *redisx.Client, tracer *obs.Tracer, metrics *obs.Metrics, tx *db.TxManager) (*cron.Scheduler, error) {
	funcs := map[string]cron.Func{
		"cleanup_expired_secrets": job.CleanupExpiredSecrets(store.NewSecretDBStore(tx)),
	}
	return cron.New(opts.jobs, client, tracer, metrics, funcs)
}
