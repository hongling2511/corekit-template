#!/usr/bin/env bash
# Deploys the image app:check with the Helm chart into a throwaway kind
# cluster and checks it as a user would: migrated before it serves, the API
# reachable, the management port not, every role ready, and no request
# failing through a rolling release.
# Usage: make docker IMAGE=app:check && bash scripts/check-deploy.sh
# KIND_NODE_IMAGE and KIND_CONFIG pick another node image and cluster
# configuration; KEEP=1 keeps the cluster.
set -euo pipefail
cd "$(dirname "$0")/.."

name=app-check
api=http://127.0.0.1:18080
chart=deploy/helm/app
export KUBECONFIG
KUBECONFIG=$(mktemp)
work=$(mktemp -d)

finish() {
  code=$?
  if [[ $code -ne 0 ]]; then
    kubectl get pods,jobs -o wide || true
    for role in migrate serve worker cron; do
      kubectl logs --tail=20 -l "app.kubernetes.io/component=$role" || true
    done
  fi
  [[ -n ${KEEP:-} ]] || kind delete cluster --name "$name" >/dev/null 2>&1
  rm -rf "$work" "$KUBECONFIG"
  exit "$code"
}
trap finish EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }
# Over TCP, as the program and the readiness probe connect. The password is
# in the environment: with -p the client prints a warning, and hiding that
# would hide errors too.
sql() { kubectl exec deploy/mysql -- env MYSQL_PWD=dev mysql -h127.0.0.1 -uroot app -Nse "$1"; }
post() { curl -sS -m 10 "$api$1" -H 'Content-Type: application/json' "${@:3}" -d "$2"; }

kind create cluster --name "$name" --config "${KIND_CONFIG:-deploy/kind/cluster.yaml}" --wait 90s ${KIND_NODE_IMAGE:+--image "$KIND_NODE_IMAGE"}
for image in mysql:8.4 redis:7-alpine; do
  docker image inspect "$image" >/dev/null 2>&1 || docker pull -q "$image"
done
# Not `kind load`: it fails on images Docker's containerd store keeps for one platform.
docker save app:check mysql:8.4 redis:7-alpine | docker exec -i "$name-control-plane" ctr -n k8s.io images import - >/dev/null
kubectl apply -f deploy/kind/deps.yaml >/dev/null
kubectl create secret generic app-secrets \
  --from-literal=APP_DB_DSN='root:dev@tcp(mysql:3306)/app?parseTime=true' \
  --from-literal=APP_AUTH_JWT_KEY="$(head -c 32 /dev/urandom | base64)" >/dev/null
kubectl rollout status deploy/mysql deploy/redis --timeout=120s >/dev/null

echo "== install"
release() {
  helm upgrade --install app "$chart" --wait --timeout 3m \
    --set image.repository=app,image.tag=check,image.pullPolicy=Never \
    --set existingSecret=app-secrets,service.type=NodePort,service.nodePort=30080 "$@" >/dev/null
}
release
version=$(sql 'SELECT MAX(version_id) FROM goose_db_version') || fail "cannot query the database"
[[ $version -ge 1 ]] || fail "the database is not migrated: version '$version'"

echo "== the management port is on no Service"
kubectl get service -l app.kubernetes.io/instance=app -o jsonpath='{.items[*].spec.ports[*].targetPort}' | grep -qx http ||
  fail "a Service has a port besides the API's"

echo "== API"
pod=$(kubectl get pod -l app.kubernetes.io/component=serve -o jsonpath='{.items[0].metadata.name}')
id=$(kubectl exec -i "$pod" -- /app version >/dev/null && kubectl run create-user --rm -i --quiet --restart=Never \
  --image=app:check --image-pull-policy=Never --overrides='{"spec":{"containers":[{"name":"create-user","image":"app:check",
  "imagePullPolicy":"Never","args":["create-user","--name=root"],"env":[{"name":"APP_USER_PASSWORD","value":"a password"}],
  "envFrom":[{"secretRef":{"name":"app-secrets"}}]}]}}' | sed -n 's/.*"user created","id":"\([0-9]*\)".*/\1/p')
[[ -n $id ]] || id=$(sql "SELECT id FROM users WHERE name = 'root'")
[[ -n $id ]] || fail "create-user made no user"
login="{\"user_id\":\"$id\",\"password\":\"a password\"}"
post /login "$login" | grep -q '"code":0' || fail "login"

echo "== no request fails through a rolling release"
(
  while [[ ! -e $work/stop ]]; do
    curl -sS -m 10 -o /dev/null -w '%{http_code}\n' "$api/login" -H 'Content-Type: application/json' -d "$login" 2>&1 || true
  done >"$work/a"
) &
(
  while [[ ! -e $work/stop ]]; do
    curl -sS -m 10 -o /dev/null -w '%{http_code}\n' "$api/login" -H 'Content-Type: application/json' -d "$login" 2>&1 || true
  done >"$work/b"
) &
before=$(kubectl get pod -l app.kubernetes.io/component=serve -o name | sort)
release --set config.log.level=debug # a changed configuration replaces the pods
for _ in $(seq 60); do # until the old pods are gone, not only the new ready
  now=$(kubectl get pod -l app.kubernetes.io/component=serve -o name | sort)
  [[ -n $(comm -12 <(echo "$before") <(echo "$now")) ]] || break
  sleep 1
done
[[ -z $(comm -12 <(echo "$before") <(echo "$now")) ]] || fail "the old pods are still there"
touch "$work/stop"
wait
total=$(cat "$work"/[ab] | wc -l)
bad=$(cat "$work"/[ab] | grep -vcx 200 || true)
[[ $total -ge 20 && $bad -eq 0 ]] || { sort "$work"/[ab] | uniq -c >&2; fail "$bad of $total requests failed"; }
echo "OK: $total requests, none failed"
