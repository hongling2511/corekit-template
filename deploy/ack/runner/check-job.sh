#!/bin/bash
# 每个任务开始前运行。只放行本仓库 main 上的部署和版本标签上的发布，
# 其它分支、PR 和别的流程在执行任何步骤之前就失败
: "${ALLOWED_REPOSITORY:?}"
case "${GITHUB_WORKFLOW_REF:-}" in
  "$ALLOWED_REPOSITORY/.github/workflows/deploy.yml@refs/heads/main") exit 0 ;;
  "$ALLOWED_REPOSITORY/.github/workflows/release.yml@refs/tags/v"*) exit 0 ;;
esac
echo "::error::This runner does not accept ${GITHUB_WORKFLOW_REF:-an unknown workflow}"
exit 1
