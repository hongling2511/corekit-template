# 发布镜像，部署到阿里云 ACK

> [!CAUTION]
> 下面的自建运行器只能注册到**私有的服务仓库**，绝不能注册到公开仓库（包括 corekit 和 corekit-template）：任何人提一个 PR，就可能在内网里执行代码。流程里的 `repository.private` 判断只防误用，PR 可以改掉它；真正的防线是不注册。

1. **构建**：推送 `v1.2.3` 标签，GitHub 的机器跑完 CI、构建镜像，推到本仓库的 GHCR（`release.yml`）。
2. **搬运**：VPC 里的运行器把同一个镜像从 GHCR 复制到 ACR 的内网地址（`release.yml`）。
3. **部署**：在 GitHub 的 Actions 页面从 `main` 手动运行 Deploy，填版本号 `1.2.3`，运行器在集群里执行 `helm upgrade`（`deploy.yml`）。
4. **拉取**：ACK 从 ACR 的内网地址免密拉取镜像，滚动更新。

所有连接都由 VPC 向外发起，ACK 的 API Server 和 ACR 都不用开公网入口。**没有设置变量 `DEPLOY_RUNNER` 时只做第 1 步**，不碰阿里云。

## 前提

- 私有的服务仓库；ACK 托管版 1.24 以上；ACR 企业版（个人版不可用于生产）；ALB Ingress。
- VPC 能访问外网（NAT 网关加 EIP），不需要入站规则。要放行的 443 端口地址：

  | 用途 | 地址 |
  |---|---|
  | 领任务、OIDC、取代码 | `github.com`、`api.github.com`、`*.actions.githubusercontent.com` |
  | 下载 Action | `codeload.github.com` |
  | 日志 | `results-receiver.actions.githubusercontent.com`、`*.blob.core.windows.net` |
  | 下载镜像 | `ghcr.io`、`pkg-containers.githubusercontent.com` |
  | 阿里云接口 | `sts.aliyuncs.com`、`cr.<地域>.aliyuncs.com` |

- 默认节点是 amd64。倚天（ARM）节点要把 `release.yml` 的 `platforms` 改成 `linux/arm64`；运行器镜像也要换成 arm64 的 helm、crane 和校验值。
- 网络插件是 Flannel 时，ALB 要求在 `deploy/ack/values.yaml` 里加 `service: {type: NodePort}`。

## 安装（管理员做一次）

`deploy/ack/runner/` 里的 `<…>` 要先换成自己的值。

### 1. 镜像放进 ACR

节点不直接从 ghcr.io 拉镜像，运行器和控制器的镜像由管理员手工推到 ACR：

```sh
acr=<实例名>-registry.<地域>.cr.aliyuncs.com   # 管理员能访问的地址
docker build --platform linux/amd64 -t $acr/ops/actions-runner:2.339.1 deploy/ack/runner
docker push $acr/ops/actions-runner:2.339.1
crane copy ghcr.io/actions/gha-runner-scale-set-controller:0.15.1 $acr/ops/gha-runner-scale-set-controller:0.15.1
```

在 ACR 里给服务的镜像仓库打开“镜像版本不可变”，同一个标签就不能被覆盖。ACR 免密组件要覆盖 `arc-systems`、`arc-runners` 和服务的命名空间，以及这些 Pod 用的 ServiceAccount。

### 2. 服务的命名空间和密钥

```sh
kubectl create namespace <命名空间>
kubectl create secret generic app-secrets --namespace <命名空间> \
  --from-literal=APP_DB_DSN='…' --from-literal=APP_AUTH_JWT_KEY='…' --from-literal=APP_REDIS_PASSWORD='…'
```

- Redis 地址等不保密的配置写进 `deploy/ack/values.yaml` 的 `config`。
- HTTPS 证书也放进这个命名空间的 Secret。AlbConfig 里要先建好 80 和 443 监听。
- 需要统一管理密钥时，用 ack-secret-manager 从 KMS 同步成同名的 Secret。

### 3. 运行器

```sh
kubectl create namespace arc-systems
kubectl create namespace arc-runners
# 细粒度令牌：只选这一个仓库，只给 Administration 读写。组织账号改用 GitHub App
kubectl create secret generic github-runner --namespace arc-runners --from-literal=github_token='…'

charts=oci://ghcr.io/actions/actions-runner-controller-charts
helm install arc $charts/gha-runner-scale-set-controller --version 0.15.1 --namespace arc-systems \
  --set image.repository=<ACR 内网地址>/ops/gha-runner-scale-set-controller

# 每个服务仓库
kubectl apply -f deploy/ack/runner/rbac.yaml
helm install ack-<服务名> $charts/gha-runner-scale-set --version 0.15.1 --namespace arc-runners \
  --values deploy/ack/runner/values.yaml
```

### 4. 推送 ACR 的 RAM 角色

在 RAM 里建 OIDC 身份提供商：颁发者 `https://token.actions.githubusercontent.com`，客户端 ID `sts.aliyuncs.com`。再建一个角色，信任策略是：

```json
{
  "Version": "1",
  "Statement": [{
    "Effect": "Allow",
    "Action": "sts:AssumeRole",
    "Principal": {"Federated": ["acs:ram::<账号 ID>:oidc-provider/<提供商名>"]},
    "Condition": {
      "StringEquals": {
        "oidc:iss": "https://token.actions.githubusercontent.com",
        "oidc:aud": "sts.aliyuncs.com"
      },
      "StringLike": {"oidc:sub": "repo:<组织>@<组织 ID>/<仓库>@<仓库 ID>:ref:refs/tags/v*"}
    }
  }]
}
```

2026-07-15 之前创建、之后也没有改名或转移的仓库，`oidc:sub` 是 `repo:<账号>/<仓库>:ref:refs/tags/v*`。填错会换不到凭证。

权限策略是：

```json
{
  "Version": "1",
  "Statement": [
    {"Effect": "Allow", "Action": "cr:GetAuthorizationToken", "Resource": "*"},
    {"Effect": "Allow", "Action": ["cr:PushRepository", "cr:PullRepository"],
     "Resource": "acs:cr:<地域>:<账号 ID>:repository/<实例 ID>/<命名空间>/<仓库>"}
  ]
}
```

### 5. 仓库变量

在私有仓库的 Settings → Secrets and variables → Actions → Variables 里填。没有 GitHub 密钥要填。

| 变量 | 含义 |
|---|---|
| `DEPLOY_RUNNER` | 运行器名 `ack-<服务名>`；填了才启用搬运和部署 |
| `ACK_NAMESPACE` | 服务的命名空间 |
| `INGRESS_HOST`、`INGRESS_TLS_SECRET` | 域名和证书 Secret 名 |
| `ACR_REGISTRY` | ACR 的**内网**地址，`<实例名>-registry-vpc.<地域>.cr.aliyuncs.com` |
| `ACR_REPOSITORY`、`ACR_INSTANCE_ID` | 镜像仓库路径（`命名空间/仓库`）和实例 ID |
| `ALIYUN_REGION` | 地域 |
| `ALIYUN_OIDC_PROVIDER_ARN`、`ALIYUN_PUSH_ROLE_ARN` | OIDC 提供商和推送角色的 ARN |

## 谁能部署

- 能推 `main` 或 `v*` 标签的人就能部署，也就能读到应用密钥（Helm 的发布记录和应用密钥在同一个命名空间）。要限制谁能推这两者；私有仓库的分支保护需要付费套餐。
- 别的分支、PR 和流程用不了运行器：`check-job.sh` 让任务在第一步之前失败。
- 部署身份只有服务命名空间里的权限，读不到运行器的 GitHub 令牌。
- 没有长期的阿里云密钥。唯一的长期凭证是 `arc-runners` 里的 GitHub 令牌，它能改仓库设置，要当生产密钥保管。

## 失败和回滚

| 情况 | 结果 |
|---|---|
| CI 失败 | GHCR 和 ACR 都没有新镜像 |
| 搬运中途断网 | 自动重试 5 次；仍失败就重跑这个任务，已经复制过的不会再推 |
| 迁移失败或超时 | 新版本不启动，旧版本继续服务，流程报错 |
| 新 Pod 起不来 | 10 分钟超时后自动回到上一版；第一次安装没有上一版，会被卸载 |
| 上线后才发现问题 | 管理员执行 `helm rollback app <修订号> --namespace <命名空间>`，修订号见 `helm history app` |

都**不会回退数据库**，所以迁移必须兼容上一个版本：先加列、后删列，分两次发布。

## 人工通道

运行器起不来（例如集群资源耗尽），或 GitHub 连不上，而镜像已经在 ACR 时，管理员用自己的 kubeconfig 部署：

```sh
git checkout v1.2.3   # Chart 与镜像同一版本
helm upgrade --install app deploy/helm/app --namespace <命名空间> --values deploy/ack/values.yaml \
  --set-string image.repository=<ACR 内网地址>/<命名空间>/<仓库> --set-string image.tag=1.2.3 \
  --set-string ingress.host=<域名> --set-string ingress.tlsSecret=<证书 Secret 名> \
  --wait=watcher --timeout 10m --rollback-on-failure --history-max 10   # Helm 4 的参数
```

访问 GitHub 经常失败时，给运行器的 `values.yaml` 加 `proxy`，指向公司合规的出口代理，并把集群内地址和 `aliyuncs.com` 放进 `noProxy`。

## 维护

- **每月重建运行器镜像**：把 `deploy/ack/runner/Dockerfile` 换成最新的官方版本，推到 ACR，再更新 `values.yaml` 里的镜像标签，用 `helm upgrade` 更新 `ack-<服务名>`。新版本发布 63 天后还没跟上，GitHub 就不再派任务。改动这个目录的 PR 会自动试建镜像；本地运行 `bash scripts/check-runner.sh`。
- **升级 ARC**：先卸载所有运行器和控制器，再重装，因为 Helm 不能升级它的 CRD。期间不能部署，服务不受影响。
- **GitHub 令牌**：到期前更换，过期后运行器领不到任务。

## 第一次接入时要确认

真实的 ACK、ACR、ALB 和运行器没有在模板仓库里验证过。第一次接入时逐条确认：ACR 与 GHCR 的镜像摘要一致；任务结束后运行器 Pod 消失；从别的分支使用运行器会在第一步之前失败；经 ALB 持续请求时，滚动发布期间没有失败。
