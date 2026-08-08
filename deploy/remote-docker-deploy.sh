#!/usr/bin/env bash
# 从本机将当前已提交源码构建为服务器架构镜像，并通过 SSH 部署到既有 Docker Compose 目录。

set -Eeuo pipefail

readonly SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
readonly REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
readonly DEFAULT_HEALTH_TIMEOUT_SECONDS="180"

REMOTE_HOST="${SUB2API_REMOTE_HOST:-}"
REMOTE_DIR="${SUB2API_REMOTE_DIR:-}"
IMAGE_TAG="${SUB2API_REMOTE_IMAGE:-}"
PLATFORM="${SUB2API_REMOTE_PLATFORM:-}"
HEALTH_TIMEOUT_SECONDS="${SUB2API_REMOTE_HEALTH_TIMEOUT_SECONDS:-${DEFAULT_HEALTH_TIMEOUT_SECONDS}}"
DEPLOY_TEMP_DIR=""

cleanup() {
    if [[ -n "${DEPLOY_TEMP_DIR}" ]]; then
        rm -rf "${DEPLOY_TEMP_DIR}"
    fi
}

trap cleanup EXIT

usage() {
    cat <<'EOF'
用法：deploy/remote-docker-deploy.sh --host <SSH目标> --remote-dir <服务器部署目录> [选项]

必填参数：
  --host <目标>             例如 root@example.com 或 SSH config 别名
  --remote-dir <目录>      服务器上包含 docker-compose.yml 和 .env 的目录

可选参数：
  --image <镜像标签>        默认：sub2api:custom-<当前 revision>
  --platform <平台>        默认按服务器 uname 映射为 linux/amd64 或 linux/arm64
  --health-timeout <秒>     默认 180
  -h, --help

脚本要求本机有 Docker、buildx、SSH、git 和 tar；服务器有 Docker Compose、gzip 和 curl。
脚本只部署当前 HEAD，要求已提交的 tracked 文件没有未提交修改；未跟踪文件不会进入镜像构建上下文。
EOF
}

fail() {
    printf '远程 Docker 部署失败：%s\n' "$1" >&2
    exit 1
}

step() {
    printf '\n==> %s\n' "$1"
}

require_command() {
    command -v "$1" >/dev/null 2>&1 || fail "缺少命令：$1"
}

parse_arguments() {
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --host)
                [[ $# -ge 2 ]] || fail '--host 缺少参数'
                REMOTE_HOST=$2
                shift 2
                ;;
            --remote-dir)
                [[ $# -ge 2 ]] || fail '--remote-dir 缺少参数'
                REMOTE_DIR=$2
                shift 2
                ;;
            --image)
                [[ $# -ge 2 ]] || fail '--image 缺少参数'
                IMAGE_TAG=$2
                shift 2
                ;;
            --platform)
                [[ $# -ge 2 ]] || fail '--platform 缺少参数'
                PLATFORM=$2
                shift 2
                ;;
            --health-timeout)
                [[ $# -ge 2 ]] || fail '--health-timeout 缺少秒数'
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
    require_command git
    require_command ssh
    require_command tar
    require_command gzip
    [[ -n "${REMOTE_HOST}" && "${REMOTE_HOST}" != -* ]] || fail '必须提供合法的 --host'
    [[ "${REMOTE_DIR}" == /* ]] || fail '--remote-dir 必须是绝对路径'
    [[ "${REMOTE_DIR}" != *$'\n'* && "${REMOTE_DIR}" != *$'\r'* ]] || fail '--remote-dir 包含非法换行'
    [[ "${HEALTH_TIMEOUT_SECONDS}" =~ ^[1-9][0-9]*$ ]] || fail '健康检查超时必须为正整数'
    if [[ -n "${IMAGE_TAG}" ]]; then
        [[ "${IMAGE_TAG}" =~ ^[A-Za-z0-9._/:@-]+$ ]] || fail '--image 格式非法'
    fi

    [[ -z "$(git -C "${REPO_ROOT}" status --porcelain --untracked-files=no)" ]] || \
        fail '当前工作区存在未提交的 tracked 修改，请先提交后再部署'
    docker info >/dev/null 2>&1 || fail '本机 Docker daemon 不可用'
    docker buildx version >/dev/null 2>&1 || fail '本机缺少 Docker buildx'
}

resolve_platform() {
    local remote_arch
    if [[ -n "${PLATFORM}" ]]; then
        [[ "${PLATFORM}" =~ ^linux/(amd64|arm64)$ ]] || fail '--platform 仅支持 linux/amd64 或 linux/arm64'
        return
    fi
    step '探测服务器架构'
    remote_arch=$(ssh "${REMOTE_HOST}" 'uname -m') || fail '无法通过 SSH 获取服务器架构'
    case "${remote_arch}" in
        x86_64|amd64) PLATFORM='linux/amd64' ;;
        aarch64|arm64) PLATFORM='linux/arm64' ;;
        *) fail "暂不支持服务器架构：${remote_arch}" ;;
    esac
    printf '服务器架构：%s（构建平台：%s）\n' "${remote_arch}" "${PLATFORM}"
}

resolve_image_tag() {
    local revision=$1
    [[ -n "${IMAGE_TAG}" ]] || IMAGE_TAG="sub2api:custom-${revision}"
}

build_image() {
    local source_dir=$1
    local revision=$2
    local build_date=$3
    local version

    version=$(tr -d '\r\n' < "${REPO_ROOT}/backend/cmd/server/VERSION")
    [[ "${version}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "无法读取合法应用版本：${version}"
    docker buildx build \
        --load \
        --platform "${PLATFORM}" \
        --build-arg "VERSION=${version}" \
        --build-arg "COMMIT=${revision}" \
        --build-arg "DATE=${build_date}" \
        --build-arg GOPROXY=https://goproxy.cn,direct \
        --build-arg GOSUMDB=sum.golang.google.cn \
        -t "${IMAGE_TAG}" \
        -f "${source_dir}/Dockerfile" \
        "${source_dir}"
}

remote_command() {
    printf 'bash -s -- %q %q %q %q' \
        "${REMOTE_DIR}" "${IMAGE_TAG}" "$1" "${HEALTH_TIMEOUT_SECONDS}"
}

main() {
    local revision build_date temp_dir source_dir command
    parse_arguments "$@"
    validate_inputs
    revision=$(git -C "${REPO_ROOT}" rev-parse --short=12 HEAD)
    resolve_image_tag "${revision}"
    resolve_platform
    build_date=$(date -u +%Y-%m-%dT%H:%M:%SZ)
    temp_dir=$(mktemp -d "${TMPDIR:-/tmp}/sub2api-remote-deploy.XXXXXX")
    DEPLOY_TEMP_DIR="${temp_dir}"
    source_dir="${temp_dir}/source"
    mkdir -p "${source_dir}"

    step "导出当前 HEAD：${revision}"
    git -C "${REPO_ROOT}" archive --format=tar HEAD | tar -xf - -C "${source_dir}"
    step "构建服务器镜像：${IMAGE_TAG}"
    build_image "${source_dir}" "${revision}" "${build_date}"
    step '传输镜像到服务器'
    docker save "${IMAGE_TAG}" | gzip -1 | ssh "${REMOTE_HOST}" 'gzip -dc | docker load' || \
        fail '镜像传输或服务器 docker load 失败'
    step '执行服务器端备份、重建和健康检查'
    command=$(remote_command "${revision}")
    ssh "${REMOTE_HOST}" "${command}" < "${SCRIPT_DIR}/server-docker-apply.sh"
    printf '\n远程部署成功：%s（源码 revision %s，平台 %s）\n' "${IMAGE_TAG}" "${revision}" "${PLATFORM}"
}

main "$@"
