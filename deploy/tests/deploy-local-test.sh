#!/usr/bin/env bash

set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
TEMP_DIR=$(mktemp -d)
trap 'rm -rf "$TEMP_DIR"' EXIT

fail() {
  printf 'deploy local test failed: %s\n' "$1" >&2
  exit 1
}

create_fake_docker() {
  local bin_dir=$1
  mkdir -p "$bin_dir"
  cat > "${bin_dir}/docker" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail

printf '%s\n' "$*" >> "$FAKE_DOCKER_LOG"

if [[ "${1:-}" == "compose" && "$*" == *" config --quiet"* && "${FAKE_DOCKER_CONFIG_FAIL:-0}" == "1" ]]; then
  exit 1
fi

if [[ "${1:-}" == "inspect" ]]; then
  container=${!#}
  if [[ "${FAKE_STOPPED_DEPENDENCIES:-0}" == "1" && "$container" != "sub2api" && ! -f "${FAKE_DOCKER_STATE_DIR}/${container}.started" ]]; then
    printf 'exited\n'
  else
    printf 'healthy\n'
  fi
fi

if [[ "${1:-}" == "start" ]]; then
  touch "${FAKE_DOCKER_STATE_DIR}/${2}.started"
fi
EOF
  chmod +x "${bin_dir}/docker"
}

create_deployment_fixture() {
  local deploy_dir=$1
  mkdir -p "$deploy_dir/data" "$deploy_dir/postgres_data" "$deploy_dir/redis_data"
  cat > "${deploy_dir}/docker-compose.yml" <<'EOF'
services:
  sub2api:
    image: weishaw/sub2api:latest
EOF
  cat > "${deploy_dir}/.env" <<'EOF'
SERVER_PORT=9090
POSTGRES_PASSWORD=preserve-database-secret
JWT_SECRET=preserve-jwt-secret
TOTP_ENCRYPTION_KEY=preserve-totp-secret
EOF
  chmod 600 "${deploy_dir}/.env"
}

run_deploy() {
  local deploy_dir=$1
  local docker_log=$2
  shift 2
  mkdir -p "${TEMP_DIR}/docker-state"
  FAKE_DOCKER_LOG="$docker_log" \
    FAKE_DOCKER_STATE_DIR="${TEMP_DIR}/docker-state" \
    FAKE_STOPPED_DEPENDENCIES=1 \
    SUB2API_DEPLOY_DIR="$deploy_dir" \
    SUB2API_HEALTH_ATTEMPTS=1 \
    SUB2API_HEALTH_INTERVAL_SECONDS=0 \
    PATH="${TEMP_DIR}/bin:$PATH" \
    "$@" "$ROOT_DIR/deploy/deploy-local.sh"
}

assert_successful_sync_and_deploy() {
  local deploy_dir="${TEMP_DIR}/success-deploy"
  local docker_log="${TEMP_DIR}/success-docker.log"
  local env_snapshot="${TEMP_DIR}/env-snapshot"
  create_deployment_fixture "$deploy_dir"

  run_deploy "$deploy_dir" "$docker_log" bash

  cmp -s "$ROOT_DIR/deploy/docker-compose.local.yml" "$deploy_dir/docker-compose.yml" || \
    fail 'deployment compose was not synchronized from the repository'
  grep -Fxq 'SERVER_PORT=9090' "$deploy_dir/.env" || fail 'existing server port was changed'
  grep -Fxq 'POSTGRES_PASSWORD=preserve-database-secret' "$deploy_dir/.env" || \
    fail 'database secret was changed'
  grep -Fxq 'JWT_SECRET=preserve-jwt-secret' "$deploy_dir/.env" || fail 'JWT secret was changed'
  grep -Fxq 'TOTP_ENCRYPTION_KEY=preserve-totp-secret' "$deploy_dir/.env" || \
    fail 'TOTP secret was changed'
  grep -Fxq 'ENABLE_SERVER_TIMING=false' "$deploy_dir/.env" || fail 'missing env value was not added'
  [[ $(grep -Fxc 'ENABLE_SERVER_TIMING=false' "$deploy_dir/.env") -eq 1 ]] || \
    fail 'missing env value was added more than once'
  [[ -f "$deploy_dir/docker-compose.yml.bak" ]] || fail 'compose backup was not created'
  [[ -f "$deploy_dir/.env.bak" ]] || fail 'env backup was not created'

  grep -Fq 'build -t sub2api:local' "$docker_log" || fail 'local image was not built'
  grep -Fq 'up -d --no-deps --force-recreate sub2api' "$docker_log" || \
    fail 'application-only compose deployment was not used'
  [[ $(grep -Fxc 'start sub2api-postgres' "$docker_log") -eq 1 ]] || \
    fail 'stopped PostgreSQL container was not started exactly once'
  [[ $(grep -Fxc 'start sub2api-redis' "$docker_log") -eq 1 ]] || \
    fail 'stopped Redis container was not started exactly once'
  if grep -Eq 'up .*\b(postgres|redis)\b' "$docker_log"; then
    fail 'database or redis was included in the compose up command'
  fi
  if grep -Fq 'preserve-database-secret' "$docker_log" || \
    grep -Fq 'preserve-jwt-secret' "$docker_log" || \
    grep -Fq 'preserve-totp-secret' "$docker_log"; then
    fail 'secret value was exposed through docker arguments'
  fi

  cp "$deploy_dir/.env" "$env_snapshot"
  run_deploy "$deploy_dir" "$docker_log" bash
  cmp -s "$env_snapshot" "$deploy_dir/.env" || fail 'second deployment changed an already synchronized env file'
}

assert_failed_validation_keeps_existing_files() {
  local deploy_dir="${TEMP_DIR}/failed-deploy"
  local docker_log="${TEMP_DIR}/failed-docker.log"
  local compose_snapshot="${TEMP_DIR}/failed-compose-snapshot"
  local env_snapshot="${TEMP_DIR}/failed-env-snapshot"
  create_deployment_fixture "$deploy_dir"
  cp "$deploy_dir/docker-compose.yml" "$compose_snapshot"
  cp "$deploy_dir/.env" "$env_snapshot"

  if FAKE_DOCKER_CONFIG_FAIL=1 run_deploy "$deploy_dir" "$docker_log" bash >/dev/null 2>&1; then
    fail 'deployment succeeded despite invalid compose configuration'
  fi

  cmp -s "$compose_snapshot" "$deploy_dir/docker-compose.yml" || \
    fail 'compose changed after validation failure'
  cmp -s "$env_snapshot" "$deploy_dir/.env" || fail 'env changed after validation failure'
  if grep -Fq 'build -t sub2api:local' "$docker_log"; then
    fail 'image build started before compose validation succeeded'
  fi
}

create_fake_docker "${TEMP_DIR}/bin"
assert_successful_sync_and_deploy
assert_failed_validation_keeps_existing_files

printf 'deploy local test passed\n'
