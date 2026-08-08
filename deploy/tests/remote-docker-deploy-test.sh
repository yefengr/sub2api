#!/usr/bin/env bash

set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
TEMP_DIR=$(mktemp -d)
trap 'rm -rf "${TEMP_DIR}"' EXIT

FAKE_BIN="${TEMP_DIR}/bin"
DOCKER_LOG="${TEMP_DIR}/docker.log"
SSH_LOG="${TEMP_DIR}/ssh.log"
BUILD_CONTEXT_FILE="${TEMP_DIR}/build-context"
mkdir -p "${FAKE_BIN}"

cat > "${FAKE_BIN}/docker" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >> "${DOCKER_LOG}"
if [[ "${1:-}" == info ]]; then
    exit 0
fi
if [[ "${1:-}" == buildx && "${2:-}" == version ]]; then
    exit 0
fi
if [[ "${1:-}" == buildx && "${2:-}" == build ]]; then
    context_dir="${@: -1}"
    test -f "${context_dir}/Dockerfile"
    test ! -e "${context_dir}/.task-context.md"
    printf '%s\n' "${context_dir}" > "${BUILD_CONTEXT_FILE}"
    exit 0
fi
if [[ "${1:-}" == save ]]; then
    printf 'fake-image-stream\n'
    exit 0
fi
EOF

cat > "${FAKE_BIN}/ssh" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >> "${SSH_LOG}"
case "${2:-}" in
    'uname -m')
        printf 'x86_64\n'
        ;;
    'gzip -dc | docker load')
        cat >/dev/null
        printf 'Loaded image: sub2api:custom-test\n'
        ;;
    bash\ -s\ --*)
        cat >/dev/null
        printf 'server apply completed\n'
        ;;
    *)
        cat >/dev/null || true
        ;;
esac
EOF

chmod +x "${FAKE_BIN}/docker" "${FAKE_BIN}/ssh"

REVISION=$(git -C "${ROOT_DIR}" rev-parse --short=12 HEAD)
DOCKER_LOG="${DOCKER_LOG}" \
SSH_LOG="${SSH_LOG}" \
BUILD_CONTEXT_FILE="${BUILD_CONTEXT_FILE}" \
PATH="${FAKE_BIN}:${PATH}" \
"${ROOT_DIR}/deploy/remote-docker-deploy.sh" \
  --host test@example.com \
  --remote-dir /srv/sub2api \
  --platform linux/amd64 \
  --image "sub2api:custom-test" \
  --health-timeout 1 \
  > "${TEMP_DIR}/output.log"

grep -Fq 'buildx build' "${DOCKER_LOG}"
grep -Fq -- '--platform linux/amd64' "${DOCKER_LOG}"
grep -Fq -- '-t sub2api:custom-test' "${DOCKER_LOG}"
grep -Fq 'test@example.com gzip -dc | docker load' "${SSH_LOG}"
grep -Fq 'test@example.com bash -s --' "${SSH_LOG}"
test -s "${BUILD_CONTEXT_FILE}"
grep -Fq '远程部署成功：sub2api:custom-test' "${TEMP_DIR}/output.log"

printf 'remote docker deploy test passed\n'
