package bootstrap

import (
	"context"
	"errors"

	"github.com/hongling2511/corekit-template/internal/task"
	"github.com/hongling2511/corekit/app"
	"github.com/hongling2511/corekit/obs"
	"github.com/hongling2511/corekit/redisx"
	"github.com/hongling2511/corekit/worker"
)

// newWorker returns the task worker, borrowing rdb, with the
// handler of every task type registered.
func newWorker(opts *Options, rdb *redisx.Client, tracer *obs.Tracer, metrics *obs.Metrics) *worker.Server {
	w := worker.NewServer(&opts.Worker, rdb, tracer, metrics)
	w.Handle(task.Welcome, task.SendWelcome)
	return w
}

// errNoRedis is the error of a subcommand or option that needs a task queue
// without redis.addr.
var errNoRedis = errors.New("redis.addr: the task queue needs a Redis server")

// WorkerCommand runs the management server and the task worker: the tasks queued
// by `serve` in the Redis redis.addr names.
func WorkerCommand(opts *Options) app.Command {
	return app.Command{
		Name:  "worker",
		Short: "Run the task worker until SIGINT or SIGTERM",
		Run: func(ctx context.Context) error {
			if opts.Redis.Addr == "" {
				return errNoRedis
			}
			tracer, err := obs.NewTracer(ctx, &opts.Tracing, Name)
			if err != nil {
				return err
			}
			// The worker and the readiness check share the process's one client.
			rdb := redisx.New(&opts.Redis, tracer)
			metrics := obs.NewMetrics()
			admin := obs.NewAdmin(&opts.Admin, metrics)
			admin.AddReadinessCheck("redis", func(ctx context.Context) error { return redisx.Ping(ctx, rdb) })
			if err := app.RunComponents(ctx, opts.Shutdown.Timeout, tracer, admin, newWorker(opts, rdb, tracer, metrics)); err != nil {
				// The connections go with the process: a worker given up at
				// the timeout may still be using the client.
				return err
			}
			return rdb.Close()
		},
	}
}
