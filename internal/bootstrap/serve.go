package bootstrap

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/hongling2511/corekit-template/internal/handler"
	"github.com/hongling2511/corekit-template/internal/service"
	"github.com/hongling2511/corekit-template/internal/store"
	"github.com/hongling2511/corekit/app"
	"github.com/hongling2511/corekit/auth"
	"github.com/hongling2511/corekit/db"
	"github.com/hongling2511/corekit/httpx"
	"github.com/hongling2511/corekit/log"
	"github.com/hongling2511/corekit/obs"
	"github.com/hongling2511/corekit/redisx"
	"github.com/hongling2511/corekit/worker"
)

// authzChannel is the Redis channel that tells the instances sharing the
// database that the authorization rules have changed.
const authzChannel = Name + ":authz:changed"

// ServeCommand runs the management server and the HTTP API. With
// redis.addr set, user reads go through a Redis cache and the task routes
// queue tasks there; with_worker also runs the task worker, before the HTTP
// server, and with_cron the scheduler, after it.
func ServeCommand(opts *Options) app.Command {
	return app.Command{
		Name:  "serve",
		Short: "Run the service until SIGINT or SIGTERM",
		Run: func(ctx context.Context) error {
			tracer, err := obs.NewTracer(ctx, &opts.Tracing, Name)
			if err != nil {
				return err
			}
			database, err := db.Open(ctx, &opts.DB, tracer)
			if err != nil {
				return err
			}
			tx := db.NewTxManager(database)
			dbUsers := store.NewUserDBStore(tx)
			var users store.UserStore = dbUsers
			// One Redis client, one connection pool, for the process: the cache,
			// the task queue and the readiness check borrow it.
			var rdb *redis.Client
			if opts.Redis.Addr != "" {
				rdb = redisx.New(&opts.Redis, tracer)
				users = store.NewCachedUserStore(users, rdb, Name)
			}
			secretStore := store.NewSecretDBStore(tx)
			userSvc := service.NewUserService(tx, users, dbUsers, secretStore)
			routes := []func(gin.IRouter){
				handler.NewUserHandler(userSvc).Routes,
				handler.NewSecretHandler(service.NewSecretService(tx, dbUsers, secretStore)).Routes,
			}
			if rdb != nil {
				routes = append(routes, handler.NewTaskHandler(userSvc, worker.NewClient(&opts.Worker, rdb, tracer)).Routes)
			}
			// Authentication, and the routes that hand out tokens, only with
			// the auth middleware: Options.Validate then ensured the key.
			if opts.authEnabled() {
				jwt, err := auth.NewJWT(&opts.Auth.JWT)
				if err != nil {
					return err
				}
				routes = append(routes, handler.NewAuthHandler(userSvc, jwt).Routes)
				strategy, err := opts.strategies.Build(auth.Deps{Passwords: userSvc.CheckPassword, APIKeys: service.APIKeys(secretStore)})
				if err != nil {
					return err
				}
				opts.middlewares.SetAuthenticator(func(ctx context.Context, r *http.Request) (context.Context, error) {
					return auth.Authenticate(ctx, r, strategy)
				}, publicRoutes...) // the routes that hand out tokens stay open
			}
			// Authorization, after authentication, with the rules the database
			// holds, kept in memory; its routes change them, and the syncer
			// loads the changes other instances make: at once when Redis
			// tells of them, else at the next reload.
			var authzSync *auth.Syncer
			if opts.authzEnabled() {
				authorizer, err := auth.NewCasbin(ctx, &opts.Authz)
				if err != nil {
					return err
				}
				var changes auth.Changes
				var notify func(ctx context.Context) error
				if rdb != nil {
					n := redisx.NewNotifier(rdb, authzChannel)
					changes, notify = n, n.Notify
				}
				svc := service.NewAuthzService(tx, store.NewAuthzRuleDBStore(tx), authorizer, notify)
				if err := svc.Load(ctx); err != nil {
					return err
				}
				authzSync = auth.NewSyncer(&opts.Authz, func(ctx context.Context) error {
					// A trace of its own, like a job's run.
					ctx, traceID, end := tracer.StartServerSpan(ctx, "authz reload", nil)
					defer end()
					return svc.Load(log.WithTraceID(ctx, traceID))
				}, changes)
				opts.authorizer = authorizer
				routes = append(routes, handler.NewAuthzHandler(svc, authorizer, httpx.Fail).Routes)
			}
			optional, err := opts.middlewares.Build(httpx.Fail)
			if err != nil {
				return err
			}
			metrics := obs.NewMetrics()
			server := httpx.New(&opts.HTTP, tracer, metrics, func(r gin.IRouter) {
				for _, add := range routes {
					add(r)
				}
			}, optional...)
			// The tracer and the management server start first and stop last:
			// probes and metrics answer while the others drain, and the last
			// spans are flushed after them, all within shutdown.timeout.
			admin := obs.NewAdmin(&opts.Admin, metrics)
			admin.AddReadinessCheck("db", func(ctx context.Context) error { return db.Ping(ctx, database) })
			if rdb != nil {
				admin.AddReadinessCheck("redis", func(ctx context.Context) error { return redisx.Ping(ctx, rdb) })
			}
			components := []app.Component{tracer, admin}
			if opts.WithWorker {
				// The worker starts before the HTTP server and stops after it:
				// the tasks its last requests queue can still run.
				components = append(components, newWorker(opts, rdb, tracer, metrics))
			}
			if authzSync != nil {
				components = append(components, authzSync) // stops after the servers it serves
			}
			components = append(components, server)
			if opts.WithCron {
				scheduler, err := newScheduler(opts, rdb, tracer, metrics, tx)
				if err != nil {
					return err
				}
				components = append(components, scheduler)
			}
			// The drain runs last so it stops first: /readyz fails at once and
			// the others keep serving through the drain window.
			components = append(components, admin.Drain(opts.Shutdown.DrainWindow))
			if err := app.RunComponents(ctx, opts.Shutdown.Timeout, components...); err != nil {
				// The connections go with the process: a worker or job run
				// given up at the timeout may still be using the Redis client.
				return err
			}
			if rdb != nil {
				_ = rdb.Close() // every component borrowing it has stopped
			}
			// After a clean stop no statement is in flight: Close returns at once.
			return db.Close(context.WithoutCancel(ctx), database)
		},
	}
}
