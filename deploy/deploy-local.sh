#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
REPO_ROOT=${SUB2API_REPO_ROOT:-$(cd "${SCRIPT_DIR}/.." && pwd)}
DEPLOY_DIR=${SUB2API_DEPLOY_DIR:-/Users/yefeng/Docker/Sub2API}
SOURCE_COMPOSE="${REPO_ROOT}/deploy/docker-compose.local.yml"
SOURCE_ENV_EXAMPLE="${REPO_ROOT}/deploy/.env.example"
TARGET_COMPOSE="${DEPLOY_DIR}/docker-compose.yml"
TARGET_ENV="${DEPLOY_DIR}/.env"
LOCAL_IMAGE="sub2api:local"
APP_SERVICE="sub2api"
APP_CONTAINER="sub2api"
POSTGRES_SERVICE="postgres"
POSTGRES_CONTAINER="sub2api-postgres"
REDIS_SERVICE="redis"
REDIS_CONTAINER="sub2api-redis"
DEFAULT_HEALTH_ATTEMPTS=45
DEFAULT_HEALTH_INTERVAL_SECONDS=2

CANDIDATE_COMPOSE=""
CANDIDATE_ENV=""
OVERRIDE_COMPOSE=""
EXISTING_KEYS_FILE=""
MISSING_ENV_FILE=""

log() {
  printf '[deploy-local] %s\n' "$*"
}

fail() {
  printf '[deploy-local] 错误：%s\n' "$*" >&2
  exit 1
}

cleanup() {
  local path
  for path in \
    "$CANDIDATE_COMPOSE" \
    "$CANDIDATE_ENV" \
    "$OVERRIDE_COMPOSE" \
    "$EXISTING_KEYS_FILE" \
    "$MISSING_ENV_FILE"
  do
    if [[ -n "$path" && -e "$path" ]]; then
      rm -f -- "$path"
    fi
  done
}

trap cleanup EXIT

require_file() {
  [[ -f "$1" ]] || fail "缺少文件：$1"
}

require_existing_env_key() {
  local key=$1
  grep -Eq "^${key}=" "$TARGET_ENV" || \
    fail "现有 .env 缺少敏感配置 ${key}，请手动设置后再部署"
}

preflight() {
  command -v docker >/dev/null 2>&1 || fail "未安装 Docker"
  docker compose version >/dev/null 2>&1 || fail "Docker Compose 不可用"
  docker info >/dev/null 2>&1 || fail "Docker 服务未运行，请先启动 Docker 或 OrbStack"

  [[ -d "$DEPLOY_DIR" ]] || fail "部署目录不存在：$DEPLOY_DIR"
  [[ -w "$DEPLOY_DIR" ]] || fail "部署目录不可写：$DEPLOY_DIR"
  require_file "$SOURCE_COMPOSE"
  require_file "$SOURCE_ENV_EXAMPLE"
  require_file "$TARGET_COMPOSE"
  require_file "$TARGET_ENV"
  require_file "${REPO_ROOT}/Dockerfile"

  # 敏感值不能从示例模板自动补入，避免部署占位密码或轮换既有密钥。
  require_existing_env_key "POSTGRES_PASSWORD"
  require_existing_env_key "JWT_SECRET"
  require_existing_env_key "TOTP_ENCRYPTION_KEY"
}

prepare_temp_files() {
  CANDIDATE_COMPOSE=$(mktemp "${DEPLOY_DIR}/.docker-compose.yml.next.XXXXXX")
  CANDIDATE_ENV=$(mktemp "${DEPLOY_DIR}/.env.next.XXXXXX")
  OVERRIDE_COMPOSE=$(mktemp "${DEPLOY_DIR}/.docker-compose.local-image.XXXXXX")
  EXISTING_KEYS_FILE=$(mktemp "${DEPLOY_DIR}/.env.keys.XXXXXX")
  MISSING_ENV_FILE=$(mktemp "${DEPLOY_DIR}/.env.missing.XXXXXX")

  cp "$SOURCE_COMPOSE" "$CANDIDATE_COMPOSE"
  cp "$TARGET_ENV" "$CANDIDATE_ENV"
  chmod 600 "$CANDIDATE_ENV"

  cat > "$OVERRIDE_COMPOSE" <<EOF
services:
  ${APP_SERVICE}:
    image: ${LOCAL_IMAGE}
    pull_policy: never
EOF
}

collect_existing_env_keys() {
  local line
  while IFS= read -r line || [[ -n "$line" ]]; do
    if [[ "$line" =~ ^([A-Za-z_][A-Za-z0-9_]*)= ]]; then
      printf '%s\n' "${BASH_REMATCH[1]}" >> "$EXISTING_KEYS_FILE"
    fi
  done < "$TARGET_ENV"
  sort -u "$EXISTING_KEYS_FILE" -o "$EXISTING_KEYS_FILE"
}

merge_missing_env_values() {
  local line key missing_count=0
  collect_existing_env_keys

  while IFS= read -r line || [[ -n "$line" ]]; do
    if [[ "$line" =~ ^([A-Za-z_][A-Za-z0-9_]*)= ]]; then
      key=${BASH_REMATCH[1]}
      if ! grep -Fqx -- "$key" "$EXISTING_KEYS_FILE"; then
        printf '%s\n' "$line" >> "$MISSING_ENV_FILE"
        printf '%s\n' "$key" >> "$EXISTING_KEYS_FILE"
        missing_count=$((missing_count + 1))
      fi
    fi
  done < "$SOURCE_ENV_EXAMPLE"

  if [[ "$missing_count" -gt 0 ]]; then
    {
      printf '\n# 由 deploy-local.sh 从当前仓库 .env.example 补充\n'
      cat "$MISSING_ENV_FILE"
    } >> "$CANDIDATE_ENV"
  fi

  log "环境变量检查完成，新增 ${missing_count} 个缺失项，已有值保持不变"
}

validate_candidate_config() {
  log "验证同步后的 Compose 和环境变量"
  docker compose \
    --project-directory "$DEPLOY_DIR" \
    --env-file "$CANDIDATE_ENV" \
    -f "$CANDIDATE_COMPOSE" \
    -f "$OVERRIDE_COMPOSE" \
    config --quiet
}

source_version() {
  if [[ -x "${REPO_ROOT}/backend/scripts/resolve-version.sh" ]]; then
    "${REPO_ROOT}/backend/scripts/resolve-version.sh"
  else
    printf 'local\n'
  fi
}

source_commit() {
  local commit="local"
  if git -C "$REPO_ROOT" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    commit=$(git -C "$REPO_ROOT" rev-parse --short=12 HEAD)
    if [[ -n "$(git -C "$REPO_ROOT" status --porcelain)" ]]; then
      commit="${commit}-dirty"
    fi
  fi
  printf '%s\n' "$commit"
}

build_image() {
  local version commit build_date
  version=$(source_version)
  commit=$(source_commit)
  build_date=$(date -u +%Y-%m-%dT%H:%M:%SZ)

  log "构建镜像 ${LOCAL_IMAGE}（版本 ${version}，提交 ${commit}）"
  docker build \
    -t "$LOCAL_IMAGE" \
    --build-arg "VERSION=${version}" \
    --build-arg "COMMIT=${commit}" \
    --build-arg "DATE=${build_date}" \
    --build-arg "GOPROXY=https://goproxy.cn,direct" \
    --build-arg "GOSUMDB=sum.golang.google.cn" \
    -f "${REPO_ROOT}/Dockerfile" \
    "$REPO_ROOT"
}

activate_candidate_config() {
  log "更新部署目录中的 Compose，并补齐缺失环境变量"
  cp -p "$TARGET_COMPOSE" "${TARGET_COMPOSE}.bak"
  cp -p "$TARGET_ENV" "${TARGET_ENV}.bak"
  chmod 600 "${TARGET_ENV}.bak"

  chmod 644 "$CANDIDATE_COMPOSE"
  mv "$CANDIDATE_COMPOSE" "$TARGET_COMPOSE"
  CANDIDATE_COMPOSE=""
  mv "$CANDIDATE_ENV" "$TARGET_ENV"
  CANDIDATE_ENV=""
  chmod 600 "$TARGET_ENV"
}

compose_app() {
  docker compose \
    --project-directory "$DEPLOY_DIR" \
    --env-file "$TARGET_ENV" \
    -f "$TARGET_COMPOSE" \
    -f "$OVERRIDE_COMPOSE" \
    "$@"
}

container_status() {
  docker inspect \
    --format '{{if not .State.Running}}{{.State.Status}}{{else if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' \
    "$1" 2>/dev/null || true
}

wait_for_container() {
  local container=$1
  local label=$2
  local attempts=${SUB2API_HEALTH_ATTEMPTS:-$DEFAULT_HEALTH_ATTEMPTS}
  local interval=${SUB2API_HEALTH_INTERVAL_SECONDS:-$DEFAULT_HEALTH_INTERVAL_SECONDS}
  local current status=""

  for ((current = 1; current <= attempts; current++)); do
    status=$(container_status "$container")
    case "$status" in
      healthy|running)
        log "${label} 状态：${status}"
        return 0
        ;;
      unhealthy|exited|dead)
        if [[ "$current" -gt 1 ]]; then
          break
        fi
        ;;
    esac
    sleep "$interval"
  done

  log "${label} 未正常运行，最终状态：${status:-unknown}"
  return 1
}

ensure_dependency() {
  local service=$1
  local container=$2
  local label=$3
  local status

  status=$(container_status "$container")
  if [[ -z "$status" ]]; then
    log "${label} 容器不存在，使用 Compose 创建"
    compose_app up -d "$service"
  elif [[ "$status" != "healthy" && "$status" != "running" ]]; then
    log "${label} 容器当前为 ${status}，启动现有容器"
    docker start "$container" >/dev/null
  fi

  wait_for_container "$container" "$label" || \
    fail "${label} 启动失败"
}

ensure_dependencies() {
  ensure_dependency "$POSTGRES_SERVICE" "$POSTGRES_CONTAINER" "PostgreSQL"
  ensure_dependency "$REDIS_SERVICE" "$REDIS_CONTAINER" "Redis"
}

deploy_application() {
  ensure_dependencies
  log "仅重建 ${APP_SERVICE} 应用容器，不重建 PostgreSQL 和 Redis"
  compose_app up -d --no-deps --force-recreate "$APP_SERVICE"
}

wait_for_health() {
  log "等待应用容器健康检查"
  if ! wait_for_container "$APP_CONTAINER" "应用容器"; then
    compose_app logs --tail=80 "$APP_SERVICE" || true
    fail "应用容器未通过健康检查"
  fi
  log "部署完成"
}

main() {
  preflight
  prepare_temp_files
  merge_missing_env_values
  validate_candidate_config
  build_image
  activate_candidate_config
  deploy_application
  wait_for_health
}

main "$@"
