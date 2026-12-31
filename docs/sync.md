# 与 corekit 样例保持同步

模板的业务代码来自 corekit 仓库的样例 `cmd/sample`。样例是库的测试对象，所以是平铺的一个包，还带有演示用的路由、任务和 gRPC 服务；模板把同样的业务按目录拆开，去掉演示部分。两边不自动生成，规则是：

1. **先改样例，再改模板。** 业务行为在样例里用黑盒测试验证过，再移植过来。模板独有的只有目录结构、`configs/`、构建与部署文件和文档。
2. **升级 corekit 时对照差异。** 看样例从模板当前锁定的版本到新版本改了什么：

   ```sh
   old=<go.mod 里的提交或标签> new=<新的提交或标签>
   git -C ../corekit diff $old $new -- cmd/sample ':!*_test.go'
   go get github.com/hongling2511/corekit@$new && go mod tidy
   ```

   `tools/openapi3` 有改动时，把 `Makefile` 的 `OPENAPI3_VERSION` 一并换成 `go list -m github.com/hongling2511/corekit/tools/openapi3@$new` 给出的版本。

   按下表移植，再运行 `make gen lint test`。
3. **CI 兜底。** `instantiate` 任务用模板生成一个新项目，确认 `make gen` 没有差异，并在其中运行 lint、test、build。

| 样例（`cmd/sample`） | 模板 |
|---|---|
| `main.go` | `cmd/app/main.go`、`internal/bootstrap/options.go`、`internal/errcode` |
| `serve.go`、`tasks.go`（装配部分）、`cron.go`、`migrate.go`、`create_user.go` | `internal/bootstrap/{serve,worker,cron,migrate,create_user}.go` |
| `*_handler.go` | `internal/handler` |
| `*_service.go` | `internal/service`；其中的结构体在 `internal/model` |
| `*_store.go`、`*_store_db.go`、`user_store_cache.go` | `internal/store` |
| `*_store_fake_test.go`、`user_store_mock_test.go` | `internal/store/fake`、`internal/store/mock` |
| `tasks.go`（任务）、`cleanup_job.go` | `internal/task`、`internal/job` |
| `openapi.go`、`openapi_test.go`、`openapi.json` | `internal/handler/{openapi,openapi_test}.go`、`api/openapi.json`；注释里的 `User` 等写作 `model.User` |
| `sdk/`、`gen-openapi.sh` | `sdk/`、`scripts/gen-openapi.sh` |
| `migrations/` | `migrations/`，SQL 相同，只有注释不同 |
| `queries/`、`queries.go`、`sqlc.yaml` | `internal/store/queries/`（SQL 相同）、`internal/store/queries.go`、`sqlc.yaml` |
| `internal/{mysqldb,pgdb}`（生成的） | `internal/store/internal/{mysqldb,pgdb}`，由 `make gen` 生成，不用移植；放在这里，编译器就只允许 store 引用 |
| `demo_*.go`、`user_grpc.go`、`proto/`、`gen/`、客户端命令行 `cmd/samplectl`，以及 `token`、`labels`、`served_by` | 不带入模板 |
