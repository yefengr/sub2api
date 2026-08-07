#!/usr/bin/env bash
# 将当前工作区源码部署到本机 Docker，复用既有 PostgreSQL、Redis 和持久化数据。

set -Eeuo pipefail

readonly SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
readonly REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
readonly DEFAULT_TARGET_DIR="${HOME}/Docker/Sub2API"
readonly DEFAULT_LOCAL_IMAGE="sub2api:local"
readonly DEFAULT_BACKUP_IMAGE_PREFIX="sub2api:local-backup"
readonly DEFAULT_APP_SERVICE="sub2api"
readonly DEFAULT_POSTGRES_SERVICE="postgres"
readonly DEFAULT_REDIS_SERVICE="redis"
readonly DEFAULT_CONTAINER_PORT="8080"
readonly DEFAULT_HEALTH_TIMEOUT_SECONDS="180"
readonly HEALTH_POLL_INTERVAL_SECONDS="2"
readonly HEALTH_REQUEST_TIMEOUT_SECONDS="5"
readonly LOG_TAIL_LINES="120"

TARGET_DIR="${SUB2API_LOCAL_TARGET_DIR:-${DEFAULT_TARGET_DIR}}"
LOCAL_IMAGE="${SUB2API_LOCAL_IMAGE:-${DEFAULT_LOCAL_IMAGE}}"
BACKUP_IMAGE_PREFIX="${SUB2API_LOCAL_BACKUP_IMAGE_PREFIX:-${DEFAULT_BACKUP_IMAGE_PREFIX}}"
HEALTH_TIMEOUT_SECONDS="${SUB2API_LOCAL_HEALTH_TIMEOUT_SECONDS:-${DEFAULT_HEALTH_TIMEOUT_SECONDS}}"
COMPOSE_FILE=""
ENV_FILE=""
OVERRIDE_FILE=""
BACKUP_IMAGE=""
DATABASE_BACKUP=""

usage() {
    cat <<'EOF'
用法：deploy/local-docker-deploy.sh [--target-dir <目录>] [--image <镜像>] [--health-timeout <秒>]

默认将当前工作区部署到 ~/Docker/Sub2API，构建镜像 sub2api:local。
环境变量：
  SUB2API_LOCAL_TARGET_DIR          覆盖目标部署目录
  SUB2API_LOCAL_IMAGE               覆盖本地镜像标签
  SUB2API_LOCAL_BACKUP_IMAGE_PREFIX 覆盖旧镜像备份标签前缀
  SUB2API_LOCAL_HEALTH_TIMEOUT_SECONDS 覆盖健康检查超时
EOF
}

fail() {
    printf '本地 Docker 部署失败：%s\n' "$1" >&2
    if [[ -n "${BACKUP_IMAGE}" ]]; then
        printf '旧镜像仍保留为：%s\n' "${BACKUP_IMAGE}" >&2
    fi
    exit 1
}

step() {
    printf '\n==> %s\n' "$1"
}

require_command() {
    local command_name=$1
    command -v "${command_name}" >/dev/null 2>&1 || fail "缺少命令：${command_name}"
}

parse_arguments() {
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --target-dir)
                [[ $# -ge 2 ]] || fail "--target-dir 缺少目录"
                TARGET_DIR=$2
                shift 2
                ;;
            --image)
                [[ $# -ge 2 ]] || fail "--image 缺少镜像标签"
                LOCAL_IMAGE=$2
                shift 2
                ;;
            --health-timeout)
                [[ $# -ge 2 ]] || fail "--health-timeout 缺少秒数"
                HEALTH_TIMEOUT_SECONDS=$2
                shift 2
                ;;
            -h|--help)
                usage
                exit 0
                ;;
            *)
                fail "未知参数：$1"
                ;;
        esac
    done
}

validate_inputs() {
    require_command docker
    require_command curl
    require_command git

    [[ -d "${TARGET_DIR}" ]] || fail "目标目录不存在：${TARGET_DIR}"
    COMPOSE_FILE="${TARGET_DIR}/docker-compose.yml"
    ENV_FILE="${TARGET_DIR}/.env"
    OVERRIDE_FILE="${TARGET_DIR}/.docker-compose.local-source.yml"
    [[ -f "${COMPOSE_FILE}" ]] || fail "缺少 Compose 文件：${COMPOSE_FILE}"
    [[ -f "${ENV_FILE}" ]] || fail "缺少环境变量文件：${ENV_FILE}"
    [[ "${LOCAL_IMAGE}" =~ ^[A-Za-z0-9._/:@-]+$ ]] || fail "镜像标签格式非法：${LOCAL_IMAGE}"
    [[ "${BACKUP_IMAGE_PREFIX}" =~ ^[A-Za-z0-9._/:@-]+$ ]] || fail "备份镜像前缀格式非法"
    [[ "${HEALTH_TIMEOUT_SECONDS}" =~ ^[1-9][0-9]*$ ]] || fail "健康检查超时必须为正整数"

    docker info >/dev/null 2>&1 || fail "Docker daemon 不可用"
    docker compose version >/dev/null 2>&1 || fail "Docker Compose 不可用"
}

base_compose() {
    docker compose \
        --project-directory "${TARGET_DIR}" \
        --env-file "${ENV_FILE}" \
        -f "${COMPOSE_FILE}" \
        "$@"
}

local_compose() {
    docker compose \
        --project-directory "${TARGET_DIR}" \
        --env-file "${ENV_FILE}" \
        -f "${COMPOSE_FILE}" \
        -f "${OVERRIDE_FILE}" \
        "$@"
}

validate_compose_services() {
    local service
    local found_app=false
    local found_postgres=false
    local found_redis=false

    while IFS= read -r service; do
        case "${service}" in
            "${DEFAULT_APP_SERVICE}") found_app=true ;;
            "${DEFAULT_POSTGRES_SERVICE}") found_postgres=true ;;
            "${DEFAULT_REDIS_SERVICE}") found_redis=true ;;
        esac
    done < <(base_compose config --services)

    [[ "${found_app}" == true ]] || fail "Compose 缺少服务：${DEFAULT_APP_SERVICE}"
    [[ "${found_postgres}" == true ]] || fail "Compose 缺少服务：${DEFAULT_POSTGRES_SERVICE}"
    [[ "${found_redis}" == true ]] || fail "Compose 缺少服务：${DEFAULT_REDIS_SERVICE}"
}

write_local_override() {
    local temporary_override="${OVERRIDE_FILE}.tmp.$$"
    trap 'rm -f "${temporary_override}"' RETURN

    {
        printf 'services:\n'
        printf '  %s:\n' "${DEFAULT_APP_SERVICE}"
        printf '    image: %s\n' "${LOCAL_IMAGE}"
        printf '    pull_policy: never\n'
    } > "${temporary_override}"
    chmod 600 "${temporary_override}"
    mv "${temporary_override}" "${OVERRIDE_FILE}"
    trap - RETURN
}

start_dependencies() {
    base_compose up -d --no-recreate "${DEFAULT_POSTGRES_SERVICE}" "${DEFAULT_REDIS_SERVICE}"
}

backup_database() {
    local timestamp=$1
    local backup_dir="${TARGET_DIR}/backups/local-deploy"
    local temporary_backup

    mkdir -p "${backup_dir}"
    DATABASE_BACKUP="${backup_dir}/sub2api-${timestamp}.dump"
    temporary_backup="${DATABASE_BACKUP}.tmp"
    rm -f "${temporary_backup}"

    base_compose exec -T "${DEFAULT_POSTGRES_SERVICE}" sh -c \
        'exec pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc' > "${temporary_backup}"
    [[ -s "${temporary_backup}" ]] || fail "数据库备份为空"
    chmod 600 "${temporary_backup}"
    mv "${temporary_backup}" "${DATABASE_BACKUP}"
}

backup_local_image() {
    local timestamp=$1

    if ! docker image inspect "${LOCAL_IMAGE}" >/dev/null 2>&1; then
        return
    fi
    BACKUP_IMAGE="${BACKUP_IMAGE_PREFIX}-${timestamp}"
    docker tag "${LOCAL_IMAGE}" "${BACKUP_IMAGE}"
}

source_revision() {
    local revision
    revision=$(git -C "${REPO_ROOT}" rev-parse --short=12 HEAD 2>/dev/null || printf 'local')
    if [[ -n "$(git -C "${REPO_ROOT}" status --porcelain --untracked-files=no 2>/dev/null)" ]]; then
        revision="${revision}-dirty"
    fi
    printf '%s' "${revision}"
}

build_local_image() {
    local revision=$1
    local build_date=$2

    SUB2API_IMAGE_TAG="${LOCAL_IMAGE}" \
        SUB2API_BUILD_COMMIT="${revision}" \
        SUB2API_BUILD_DATE="${build_date}" \
        "${SCRIPT_DIR}/build_image.sh"
}

container_health_status() {
    local container_id=$1
    docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' \
        "${container_id}" 2>/dev/null || printf 'unknown'
}

wait_for_container_health() {
    local container_id=$1
    local started_at
    local now
    local status

    started_at=$(date +%s)
    while true; do
        status=$(container_health_status "${container_id}")
        [[ "${status}" == "healthy" ]] && return 0
        [[ "${status}" == "unhealthy" || "${status}" == "exited" ]] && return 1
        now=$(date +%s)
        (( now - started_at < HEALTH_TIMEOUT_SECONDS )) || return 1
        sleep "${HEALTH_POLL_INTERVAL_SECONDS}"
    done
}

resolve_health_url() {
    local published_address
    local published_host
    local published_port

    published_address=$(local_compose port "${DEFAULT_APP_SERVICE}" "${DEFAULT_CONTAINER_PORT}" | tail -n 1)
    [[ -n "${published_address}" ]] || return 1
    published_port="${published_address##*:}"
    published_host="${published_address%:*}"
    published_host="${published_host#[}"
    published_host="${published_host%]}"
    case "${published_host}" in
        0.0.0.0|::|"") published_host="127.0.0.1" ;;
    esac
    printf 'http://%s:%s/health' "${published_host}" "${published_port}"
}

wait_for_http_health() {
    local health_url=$1
    local started_at
    local now

    started_at=$(date +%s)
    while true; do
        if curl --fail --silent --show-error --max-time "${HEALTH_REQUEST_TIMEOUT_SECONDS}" \
            "${health_url}" >/dev/null 2>&1; then
            return 0
        fi
        now=$(date +%s)
        (( now - started_at < HEALTH_TIMEOUT_SECONDS )) || return 1
        sleep "${HEALTH_POLL_INTERVAL_SECONDS}"
    done
}

deploy_application() {
    local container_id
    local health_url

    local_compose up -d --no-build --pull never --no-deps --force-recreate "${DEFAULT_APP_SERVICE}"
    container_id=$(local_compose ps -q "${DEFAULT_APP_SERVICE}")
    [[ -n "${container_id}" ]] || fail "未找到应用容器"

    if ! wait_for_container_health "${container_id}"; then
        local_compose logs --tail "${LOG_TAIL_LINES}" "${DEFAULT_APP_SERVICE}" >&2 || true
        fail "应用容器未在超时内健康"
    fi

    health_url=$(resolve_health_url) || fail "无法解析宿主机发布端口"
    if ! wait_for_http_health "${health_url}"; then
        local_compose logs --tail "${LOG_TAIL_LINES}" "${DEFAULT_APP_SERVICE}" >&2 || true
        fail "宿主机健康检查失败：${health_url}"
    fi
    printf '健康检查通过：%s\n' "${health_url}"
}

print_summary() {
    local revision=$1

    printf '\n本地生产预演部署完成。\n'
    printf '源码版本：%s\n' "${revision}"
    printf '部署镜像：%s\n' "${LOCAL_IMAGE}"
    printf '数据库备份：%s\n' "${DATABASE_BACKUP}"
    if [[ -n "${BACKUP_IMAGE}" ]]; then
        printf '旧镜像备份：%s\n' "${BACKUP_IMAGE}"
        printf '回滚第一步：docker tag %s %s\n' "${BACKUP_IMAGE}" "${LOCAL_IMAGE}"
        printf '回滚第二步：使用本脚本生成的 Compose 覆盖文件重新创建 %s 服务。\n' "${DEFAULT_APP_SERVICE}"
    fi
    local_compose ps
}

main() {
    local timestamp
    local revision
    local build_date

    parse_arguments "$@"
    validate_inputs
    validate_compose_services
    timestamp=$(date -u +%Y%m%dT%H%M%SZ)-$$
    revision=$(source_revision)
    build_date=$(date -u +%Y-%m-%dT%H:%M:%SZ)

    step "启动 PostgreSQL 和 Redis"
    start_dependencies
    step "备份 PostgreSQL"
    backup_database "${timestamp}"
    step "备份当前本地镜像"
    backup_local_image "${timestamp}"
    step "构建当前工作区镜像 ${LOCAL_IMAGE}"
    build_local_image "${revision}" "${build_date}"
    step "写入本地镜像 Compose 覆盖文件"
    write_local_override
    step "重新创建应用并执行健康检查"
    deploy_application
    print_summary "${revision}"
}

main "$@"
