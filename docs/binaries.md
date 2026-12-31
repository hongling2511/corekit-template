# 从单二进制拆成多个二进制

默认是一个二进制加多个子命令：一个镜像，部署时只改启动参数。先用这种方式；只有当某个角色需要独立的发布节奏，或者想让它不带上用不到的依赖时，才拆。

每个角色都是 `internal/bootstrap` 里的一个函数，返回一个子命令，所以拆分只是多写一个入口。例如把 worker 拆出来，新建 `cmd/app-worker/main.go`：

```go
package main

import (
	"context"
	"os"

	"github.com/hongling2511/corekit/app"

	"example.com/acme/shop/internal/bootstrap"
)

func main() {
	bootstrap.Setup()
	opts := bootstrap.NewOptions()
	os.Exit(app.New(bootstrap.Name, opts, bootstrap.WorkerCommand(opts)).Run(context.Background(), os.Args[1:]))
}
```

然后：

- 从 `bootstrap.New` 里去掉 `WorkerCommand`，并在 Makefile 的 `build` 里加上新的二进制。
- `app.New` 的名字保持 `bootstrap.Name`：两边共用环境变量前缀，也共用 Redis 键，任务队列和定时任务的领取记录才对得上。
- 迁移仍只由一个二进制负责。

`bootstrap` 是一个包，所以新二进制仍会链接 gin 和两种数据库的驱动。要让它更小，把 `worker.go` 和它需要的选项移到单独的包（例如 `internal/bootstrap/worker`），并只在选项里嵌入用得到的配置块。
