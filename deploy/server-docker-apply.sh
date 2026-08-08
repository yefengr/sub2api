#!/usr/bin/env bash
# 在服务器上加载已传输的应用镜像，保留现有数据库、Redis、Beszel 和数据目录。

set -Eeuo pipefail

readonly DEFAULT_HEALTH_TIMEOUT_SECONDS="180"
readonly HEALTH_POLL_INTERVAL_SECONDS="2"
readonly HEALTH_REQUEST_TIMEOUT_SECONDS="5"
readonly LOG_TAIL_LINES="120"

TARGET_DIR=""
IMAGE_TAG=""
SOURCE_REVISION=""
HEALTH_TIMEOUT_SECONDS="${DEFAULT_HEALTH_TIMEOUT_SECONDS}"
COMPOSE_FILE=""
ENV_FILE=""
OVERRIDE_FILE=""
BACKUP_IMAGE=""
DATABASE_BACKUP=""

fail() {
    printf '服务器 Docker 部署失败：%s\n' "$1" >&2
    if [[ -n "${BACKUP_IMAGE}" ]]; then
        printf '旧应用镜像仍保留为：%s\n' "${BACKUP_IMAGE}" >&2
    fi
    exit 1
}

step() {
    printf '\n==> %s\n' "$1"
}

require_command() {
    command -v "$1" >/dev/null 2>&1 || fail "缺少命令：$1"
}

usage() {
    cat <<'EOF'
用法：server-docker-apply.sh <部署目录> <镜像标签> <源码 revision> [健康检查超时秒数]

该脚本由 remote-docker-deploy.sh 通过 SSH 传入执行，不建议手工单独调用。
EOF
}

parse_arguments() {
    if [[ $# -eq 1 && ( "$1" == '-h' || "$1" == '--help' ) ]]; then
        usage
        exit 0
    fi
    [[ $# -ge 3 && $# -le 4 ]] || { usage >&2; exit 2; }
    TARGET_DIR=$1
    IMAGE_TAG=$2
    SOURCE_REVISION=$3
    HEALTH_TIMEOUT_SECONDS=${4:-${DEFAULT_HEALTH_TIMEOUT_SECONDS}}

    [[ "${TARGET_DIR}" == /* ]] || fail "部署目录必须是绝对路径"
    [[ "${TARGET_DIR}" != *$'\n'* && "${TARGET_DIR}" != *$'\r'* ]] || fail "部署目录包含非法换行"
    [[ "${IMAGE_TAG}" =~ ^[A-Za-z0-9._/:@-]+$ ]] || fail "镜像标签格式非法"
    [[ "${SOURCE_REVISION}" =~ ^[A-Za-z0-9._-]+$ ]] || fail "源码 revision 格式非法"
    [[ "${HEALTH_TIMEOUT_SECONDS}" =~ ^[1-9][0-9]*$ ]] || fail "健康检查超时必须为正整数"
}

base_compose() {
    docker compose \
        --project-directory "${TARGET_DIR}" \
        --env-file "${ENV_FILE}" \
        -f "${COMPOSE_FILE}" \
        "$@"
}

custom_compose() {
    docker compose \
        --project-directory "${TARGET_DIR}" \
        --env-file "${ENV_FILE}" \
        -f "${COMPOSE_FILE}" \
        -f "${OVERRIDE_FILE}" \
        "$@"
}

validate_inputs() {
    require_command docker
    require_command curl
    require_command date
    require_command awk

    COMPOSE_FILE="${TARGET_DIR}/docker-compose.yml"
    ENV_FILE="${TARGET_DIR}/.env"
    OVERRIDE_FILE="${TARGET_DIR}/.docker-compose.sub2api-image.yml"
    [[ -f "${COMPOSE_FILE}" ]] || fail "缺少 Compose 文件：${COMPOSE_FILE}"
    [[ -f "${ENV_FILE}" ]] || fail "缺少环境变量文件：${ENV_FILE}"
    docker info >/dev/null 2>&1 || fail "Docker daemon 不可用"
    docker compose version >/dev/null 2>&1 || fail "Docker Compose 不可用"
}

validate_compose_services() {
    local service
    local found_app=false
    local found_postgres=false
    local found_redis=false

    while IFS= read -r service; do
        case "${service}" in
            sub2api) found_app=true ;;
            postgres) found_postgres=true ;;
            redis) found_redis=true ;;
        esac
    done < <(base_compose config --services)

    [[ "${found_app}" == true ]] || fail "Compose 缺少服务：sub2api"
    [[ "${found_postgres}" == true ]] || fail "Compose 缺少服务：postgres"
    [[ "${found_redis}" == true ]] || fail "Compose 缺少服务：redis"
}

write_override() {
    local temporary_override="${OVERRIDE_FILE}.tmp.$$"
    trap 'rm -f "${temporary_override}"' RETURN

    {
        printf 'services:\n'
        printf '  sub2api:\n'
        printf '    image: ${SUB2API_IMAGE:?SUB2API_IMAGE is required}\n'
        printf '    pull_policy: never\n'
    } > "${temporary_override}"
    chmod 600 "${temporary_override}"
    mv "${temporary_override}" "${OVERRIDE_FILE}"
    trap - RETURN
}

write_image_env() {
    local image=$1
    local temporary_env="${ENV_FILE}.tmp.$$"
    trap 'rm -f "${temporary_env}"' RETURN

    awk -v image="${image}" '
        BEGIN { updated = 0 }
        /^SUB2API_IMAGE=/ {
            if (!updated) {
                print "SUB2API_IMAGE=" image
                updated = 1
            }
            next
        }
        { print }
        END {
            if (!updated) {
                print "SUB2API_IMAGE=" image
            }
        }
    ' "${ENV_FILE}" > "${temporary_env}"
    chmod 600 "${temporary_env}"
    mv "${temporary_env}" "${ENV_FILE}"
    export SUB2API_IMAGE="${image}"
    trap - RETURN
}

start_dependencies() {
    base_compose up -d --no-recreate postgres redis
}

backup_database() {
    local timestamp=$1
    local backup_dir="${TARGET_DIR}/backups/remote-deploy"
    local temporary_backup started_at now

    mkdir -p "${backup_dir}"
    DATABASE_BACKUP="${backup_dir}/sub2api-${timestamp}.dump"
    temporary_backup="${DATABASE_BACKUP}.tmp"
    started_at=$(date +%s)
    while true; do
        rm -f "${temporary_backup}"
        if base_compose exec -T postgres sh -c \
            'exec pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc' > "${temporary_backup}" \
            && [[ -s "${temporary_backup}" ]]; then
            chmod 600 "${temporary_backup}"
            mv "${temporary_backup}" "${DATABASE_BACKUP}"
            return
        fi
        now=$(date +%s)
        (( now - started_at < HEALTH_TIMEOUT_SECONDS )) || fail "数据库备份失败或为空"
        sleep "${HEALTH_POLL_INTERVAL_SECONDS}"
    done
}

backup_current_image() {
    local timestamp=$1
    local current_image_id

    if ! docker container inspect sub2api >/dev/null 2>&1; then
        return
    fi
    current_image_id=$(docker container inspect --format '{{.Image}}' sub2api)
    [[ -n "${current_image_id}" ]] || fail "无法读取当前应用镜像"
    BACKUP_IMAGE="sub2api:server-backup-${timestamp}"
    docker tag "${current_image_id}" "${BACKUP_IMAGE}"
}

container_health_status() {
    docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' \
        sub2api 2>/dev/null || printf 'unknown'
}

wait_for_container_health() {
    local started_at now status
    started_at=$(date +%s)
    while true; do
        status=$(container_health_status)
        [[ "${status}" == healthy ]] && return 0
        [[ "${status}" == unhealthy || "${status}" == exited || "${status}" == dead ]] && return 1
        now=$(date +%s)
        (( now - started_at < HEALTH_TIMEOUT_SECONDS )) || return 1
        sleep "${HEALTH_POLL_INTERVAL_SECONDS}"
    done
}

resolve_health_url() {
    local published_address published_host published_port
    published_address=$(custom_compose port sub2api 8080 | tail -n 1)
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
    local started_at now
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

verify_expected_image() {
    local expected_image_id running_image_id
    expected_image_id=$(docker image inspect --format '{{.Id}}' "${IMAGE_TAG}")
    running_image_id=$(docker container inspect --format '{{.Image}}' sub2api)
    [[ "${expected_image_id}" == "${running_image_id}" ]] || {
        printf '期望镜像：%s\n实际镜像：%s\n' "${expected_image_id}" "${running_image_id}" >&2
        return 1
    }
}

deploy_application() {
    local health_url

    custom_compose up -d --no-build --pull never --no-deps --force-recreate sub2api
    wait_for_container_health || return 1
    health_url=$(resolve_health_url) || return 1
    wait_for_http_health "${health_url}" || return 1
    verify_expected_image || return 1
    printf '健康检查通过：%s\n' "${health_url}"
}

rollback_application() {
    [[ -n "${BACKUP_IMAGE}" ]] || return 1
    docker image inspect "${BACKUP_IMAGE}" >/dev/null 2>&1 || return 1
    write_image_env "${BACKUP_IMAGE}"
    custom_compose up -d --no-build --pull never --no-deps --force-recreate sub2api
    wait_for_container_health
}

print_summary() {
    printf '\n服务器 Docker 部署完成。\n'
    printf '源码 revision：%s\n' "${SOURCE_REVISION}"
    printf '部署镜像：%s\n' "${IMAGE_TAG}"
    printf '环境变量：SUB2API_IMAGE=%s\n' "${IMAGE_TAG}"
    printf '数据库备份：%s\n' "${DATABASE_BACKUP}"
    printf '镜像覆盖文件：%s\n' "${OVERRIDE_FILE}"
    if [[ -n "${BACKUP_IMAGE}" ]]; then
        printf '旧应用镜像备份：%s\n' "${BACKUP_IMAGE}"
    fi
    custom_compose ps sub2api postgres redis
}

main() {
    local timestamp
    parse_arguments "$@"
    validate_inputs
    export SUB2API_IMAGE="${IMAGE_TAG}"
    validate_compose_services
    timestamp=$(date -u +%Y%m%dT%H%M%SZ)-$$

    step '启动 PostgreSQL 和 Redis（不重建）'
    start_dependencies
    step '备份 PostgreSQL'
    backup_database "${timestamp}"
    step '备份当前应用镜像'
    backup_current_image "${timestamp}"
    step "更新 .env 镜像引用：${IMAGE_TAG}"
    write_image_env "${IMAGE_TAG}"
    step '写入从 .env 读取镜像的 Compose 覆盖文件'
    write_override
    step '重新创建 sub2api 并执行健康检查'
    if ! deploy_application; then
        custom_compose logs --tail "${LOG_TAIL_LINES}" sub2api >&2 || true
        if rollback_application; then
            fail '新应用健康检查失败，已恢复旧应用镜像；数据库未自动回滚'
        fi
        fail '新应用健康检查失败，且旧应用镜像自动恢复失败；请使用数据库备份和旧镜像手工处理'
    fi
    print_summary
}

main "$@"
