# 部署

一个镜像承担全部角色，由启动参数决定：`serve`、`worker`、`cron`、`migrate`。

```sh
make docker IMAGE=registry.example.com/acme/shop:1.0.0
```

镜像分两阶段构建，运行阶段是 distroless，以非 root 用户运行，里面没有 shell。

## 用 Helm 部署

数据库 DSN、JWT 密钥、Redis 密码放进一个 Secret，键就是环境变量名：

```sh
kubectl create secret generic app-secrets \
  --from-literal=APP_DB_DSN='user:password@tcp(mysql:3306)/app?parseTime=true' \
  --from-literal=APP_AUTH_JWT_KEY="$(head -c 32 /dev/urandom | base64)"
helm upgrade --install app deploy/helm/app --wait \
  --set image.repository=registry.example.com/acme/shop,image.tag=1.0.0 \
  --set existingSecret=app-secrets
```

其余配置写在 `values.yaml` 的 `config` 下，会成为 ConfigMap；把密钥写进 `config` 时 Chart 拒绝渲染。

- **迁移**：每次安装和升级前先运行 `migrate`，失败则发布中止，新版本不会启动。旧版本此时仍在接流量，所以迁移必须与上一版本兼容：先加列、后删列，分两次发布。
- **探针**：存活探针是 `/livez`，就绪探针是 `/readyz`，都走管理端口。管理端口不在任何 Service 上。
- **滚动发布**：新 Pod 就绪后才停旧 Pod；旧 Pod 先等流量摘除，再处理完在途请求后退出。

部署到阿里云 ACK 的完整流程（推标签发布镜像，手动部署）见 [deploy-ack.md](deploy-ack.md)。

## 不用 Helm

`deploy/k8s` 是由 Chart 生成的清单，改 Chart 后运行 `make manifests` 重新生成，不要手改。没有 Helm 就没有发布钩子，迁移要自己先执行：

```sh
kubectl delete job app-migrate --ignore-not-found
kubectl apply -f deploy/k8s/migrate.yaml
kubectl wait --for=condition=complete job/app-migrate --timeout=5m
kubectl apply -f deploy/k8s/app.yaml
```

## 在本地集群里验证

需要 Docker、kind、helm、kubectl：

```sh
make docker IMAGE=app:check && bash scripts/check-deploy.sh
```

脚本在一次性的 kind 集群里部署 Chart，检查迁移、探针、API 和管理端口，并确认滚动发布期间没有请求失败。CI 运行同一个脚本。
