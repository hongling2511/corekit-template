# corekit-template

用 [corekit](https://github.com/hongling2511/corekit) 写后端服务的项目模板：一个能直接运行的小业务（用户与密钥的增删改查、登录与按角色鉴权、一个异步任务、一个定时清理任务）。新项目从修改它开始。

## 新建项目

需要 Go 1.26 以上；测试和本地运行还需要 Docker。

```sh
go install golang.org/x/tools/cmd/gonew@latest
gonew github.com/hongling2511/corekit-template example.com/acme/shop
cd shop
git init && make lint test build
```

`gonew` 会改好 `go.mod` 和全部 import。接着给程序改名（默认叫 `app`）：

```sh
bash scripts/rename.sh shop
```

名字决定环境变量前缀（`shop` 对应 `SHOP_`）、Redis 键前缀和追踪里的服务名；脚本会改好代码、配置、文档和 Helm Chart 里的每一处。共用一个 Redis 的服务必须各用各的名字。目录名 `cmd/app`、Chart 名和本地数据库名 `app` 不受影响，可以不改。

以下只对模板自身有意义，新项目里可以删除或改写：

- 本 README，以及 `.github/workflows/ci.yml` 里的 `instantiate` 任务、`scripts/check-instantiate.sh` 和 `docs/sync.md`。

## 本地运行

```sh
make up     # 用 Docker 启动 MySQL 和 Redis
make run    # 执行迁移，然后在一个进程里运行 API、worker 和 cron
```

API 在 `:8080`，管理端口（探针、指标、pprof）在 `:8081`。创建第一个用户，并在数据库里授予管理员角色：

```sh
printf 'a password' | go run ./cmd/app create-user -c configs/dev.yaml --name root   # 日志里的 id 就是登录用的 user_id
docker compose exec mysql mysql -uroot -pdev app \
  -e "INSERT INTO authz_rules (type, v0, v1) VALUES ('g', '1', 'admin')"             # 1 换成上面的 id
curl -s localhost:8080/login -H 'Content-Type: application/json' -d '{"user_id":"1","password":"a password"}'
```

角色在一个 `authz.reload_interval`（默认 1 分钟）内生效。之后的授权都可以由这个管理员通过 `/authz/rules` 完成。

## 子命令

| 命令 | 作用 |
|---|---|
| `serve` | HTTP API；`--with_worker`、`--with_cron` 让它同时承担另外两个角色 |
| `worker` | 消费异步任务（需要 `redis.addr`） |
| `cron` | 运行定时任务（需要 `redis.addr`），多副本下每个触发时刻至多执行一次 |
| `migrate` | 把数据库升级到最新版本 |
| `create-user` | 创建用户；密码从 `APP_USER_PASSWORD` 或标准输入读取 |
| `version`、`errcodes`、`config print` | 构建信息、错误码文档、脱敏后的生效配置 |

配置的优先级是 命令行参数 > 环境变量 > 配置文件（`-c`）> 默认值，键 `db.dsn` 对应环境变量 `APP_DB_DSN`。`configs/` 下有各环境的样例；数据库 DSN、JWT 密钥、Redis 密码只放环境变量。

## 目录

| 目录 | 内容 |
|---|---|
| `cmd/app` | 入口，只调用 `bootstrap`；端到端测试也在这里 |
| `internal/bootstrap` | 组装：选项、各子命令、依赖的构造与注入 |
| `internal/handler` | HTTP 适配；`gin.Context` 到此为止 |
| `internal/service` | 业务逻辑与事务边界；不认识 HTTP 和数据库 |
| `internal/store` | 数据接口与数据库实现；`queries` 是手写的 SQL，`internal` 是 sqlc 由它生成的代码；`fake` 是内存实现，`mock` 由接口生成 |
| `internal/model` | 各层之间传递的结构体 |
| `internal/task`、`internal/job` | 异步任务、定时任务 |
| `internal/errcode` | 业务错误码（`11xxxx` 起） |
| `migrations` | 数据库迁移，MySQL 与 PostgreSQL 各一份，编译进二进制 |
| `deploy` | Helm Chart、由它生成的 K8s 清单、本地集群配置 |
| `api` | OpenAPI 3 文档，由 `internal/handler` 的注释生成 |
| `sdk` | Go 客户端，由该文档生成（只有 `sdk.go` 及其测试是手写的），供其他服务引用 |
| `configs`、`docs` | 配置样例、文档 |

handler → service → store 的方向由 `make lint` 检查。

## 加一个功能

1. `migrations/` 加迁移（两种数据库各一份；只用一种见[只用一种数据库](#只用一种数据库)）。
2. `internal/store/queries/` 写 SQL（两种数据库各一份，查询名、参数和列要一致），运行 `make gen`，sqlc 会对照迁移检查并生成 Go 代码。PostgreSQL 的主键和外键是 `NUMERIC(20)`，新表的这些列要加进 `sqlc.yaml` 的 `overrides`，否则生成字符串。
3. `internal/model` 加结构体，`internal/store` 加接口与数据库实现，`internal/store/fake` 加内存实现。数据库实现通过 `queries(ctx, s.tx)` 调用生成的方法，自动加入调用方的事务；方法有参数结构体、返回行或新 ID 时，在 `internal/store/queries.go` 的 `pgQueries` 里加一个转换，漏了就不能编译。
4. `internal/service` 写逻辑，用 fake 做单元测试；`internal/errcode` 加错误码后运行 `make gen`。
5. `internal/handler` 加路由，在 `internal/bootstrap/serve.go` 里接上。列表接口用 `httpx.BindPage` 读取 `page` 和 `page_size`（默认 20，最大 100），用 `httpx.List` 答当前页和总数。
6. 给处理函数写接口注释，写法照 `internal/handler/user.go`：`@ID` 是 SDK 的方法名；`@Failure` 写状态码与“错误码 说明”；请求和响应结构体用 `// @name` 命名。运行 `make gen`，更新 `api/openapi.json` 和 `sdk/`，一并提交。漏写或写错路径、错误码时测试会失败；新的 handler 类型要加进 `internal/handler/openapi_test.go` 的列表。
7. 按角色鉴权按路径放行：`admin` 默认可访问全部路径，其它角色要加规则。

异步任务：在 `internal/task` 加类型名和处理函数，在 `bootstrap/worker.go` 的 `newWorker` 里注册。定时任务：在 `internal/job` 加函数，在 `bootstrap/cron.go` 的 `registerJobs` 和 `newScheduler` 里注册。

## 只用一种数据库

删掉另一种数据库的 `migrations/<数据库>`、`internal/store/queries/<数据库>` 和 `sqlc.yaml` 里的那一段，测试里也去掉它，然后运行 `make gen`。`internal/store/queries.go` 里：

- **只留 MySQL：** 删掉 `pgQueries`，`queries` 直接返回 `mysqldb.New(tx.SQL(ctx))`。
- **只留 PostgreSQL：** 同样删掉 `pgQueries`，返回 `pgdb.New(tx.SQL(ctx))`，并把 store 里的 `mysqldb` 换成 `pgdb`；新建方法返回的 ID 已是 `uint64`。

## 给其他服务调用

`sdk` 不在 `internal/` 下，别的 Go 程序可以直接引用；其他语言用 `api/openapi.json` 生成。接口的标题和说明在 `internal/handler/openapi.go`。

```go
c, err := sdk.New("https://api.example.com", sdk.WithToken(token)) // token 来自 LoginWithResponse
r, err := c.GetUserWithResponse(ctx, "42")
var e *sdk.Error
if errors.As(err, &e) && e.Code == 110001 { /* 没有这个用户 */ }
fmt.Println(r.JSON200.Data.Name)
```

SDK 与服务在同一个模块，引用它会把服务的依赖写进对方的 `go.sum`，但只编译用到的包。

## 更多文档

- [构建镜像、部署到 Kubernetes](docs/deploy.md)
- [升级数据库前的检查](docs/upgrade.md)
- [拆成多个二进制](docs/binaries.md)
- [把一份数据扇出到多个下游](docs/fan-out.md)
- [发布镜像，部署到阿里云 ACK](docs/deploy-ack.md)
- [与 corekit 样例保持同步](docs/sync.md)（仅模板维护者）
- [错误码](docs/errcodes.md)
