# GitHub 官方的运行器，加上 helm 和 crane，任务里不用再下载工具。
# 每月换成最新的官方版本重建一次。换版本时一并换校验值：
#   helm   https://get.helm.sh/helm-<版本>-linux-amd64.tar.gz.sha256sum
#   crane  https://github.com/google/go-containerregistry/releases 里的 checksums.txt
FROM ghcr.io/actions/actions-runner:2.339.1

ARG HELM_VERSION=v4.3.3
ARG HELM_SHA256=6cdf79e68da335e67f615c89c9ff090ff4733dbfef5ee8fd5f93ffbdd7460656
ARG CRANE_VERSION=v0.22.1
ARG CRANE_SHA256=0ab7a1d6932a213aed964ce97666c3077fe691c8606413674a8b3e0b9ec4cda0

USER root
RUN set -eux; cd /tmp; \
    curl -fsSLo helm.tgz "https://get.helm.sh/helm-$HELM_VERSION-linux-amd64.tar.gz"; \
    curl -fsSLo crane.tgz "https://github.com/google/go-containerregistry/releases/download/$CRANE_VERSION/go-containerregistry_Linux_x86_64.tar.gz"; \
    echo "$HELM_SHA256  helm.tgz" | sha256sum -c; \
    echo "$CRANE_SHA256  crane.tgz" | sha256sum -c; \
    tar -xzf helm.tgz -C /usr/local/bin --strip-components=1 linux-amd64/helm; \
    tar -xzf crane.tgz -C /usr/local/bin crane; \
    rm helm.tgz crane.tgz
COPY --chmod=755 check-job.sh /opt/runner/check-job.sh
USER runner
