#!/usr/bin/env bash
# 本地构建镜像的快速脚本，避免在命令行反复输入构建参数。

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
IMAGE_TAG="${SUB2API_IMAGE_TAG:-sub2api:latest}"
BUILD_COMMIT="${SUB2API_BUILD_COMMIT:-docker}"
BUILD_DATE="${SUB2API_BUILD_DATE:-}"

build_args=(
    --build-arg GOPROXY=https://goproxy.cn,direct
    --build-arg GOSUMDB=sum.golang.google.cn
    --build-arg "COMMIT=${BUILD_COMMIT}"
)
if [[ -n "${BUILD_DATE}" ]]; then
    build_args+=(--build-arg "DATE=${BUILD_DATE}")
fi

docker build -t "${IMAGE_TAG}" \
    "${build_args[@]}" \
    -f "${REPO_ROOT}/Dockerfile" \
    "${REPO_ROOT}"
