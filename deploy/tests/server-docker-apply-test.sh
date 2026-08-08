#!/usr/bin/env bash

set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
TEMP_DIR=$(mktemp -d)
trap 'rm -rf "${TEMP_DIR}"' EXIT

TARGET_DIR="${TEMP_DIR}/target"
FAKE_BIN="${TEMP_DIR}/bin"
DOCKER_LOG="${TEMP_DIR}/docker.log"
CURL_LOG="${TEMP_DIR}/curl.log"
STATE_FILE="${TEMP_DIR}/state"
mkdir -p "${TARGET_DIR}" "${FAKE_BIN}"
touch "${TARGET_DIR}/.env"
printf 'services:\n  sub2api: {}\n  postgres: {}\n  redis: {}\n  beszel: {}\n' > "${TARGET_DIR}/docker-compose.yml"

cat > "${FAKE_BIN}/docker" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >> "${DOCKER_LOG}"

if [[ "${1:-}" == info ]]; then
    exit 0
fi
if [[ "${1:-}" == compose ]]; then
    if [[ "$*" == *" version"* ]]; then
        exit 0
    elif [[ "$*" == *" config --services"* ]]; then
        printf 'postgres\nredis\nsub2api\nbeszel\n'
    elif [[ "$*" == *" exec -T postgres "* ]]; then
        printf 'fake-postgres-backup\n'
    elif [[ "$*" == *" up -d --no-build --pull never --no-deps --force-recreate sub2api"* ]]; then
        if [[ -f "${STATE_FILE}" ]]; then
            printf 'rollback\n' > "${STATE_FILE}"
        else
            printf 'deployed\n' > "${STATE_FILE}"
        fi
    elif [[ "$*" == *" port sub2api 8080"* ]]; then
        printf '0.0.0.0:28080\n'
    elif [[ "$*" == *" ps sub2api postgres redis"* ]]; then
        printf 'sub2api healthy\npostgres healthy\nredis healthy\n'
    fi
    exit 0
fi
if [[ "${1:-}" == container && "${2:-}" == inspect ]]; then
    if [[ "$*" == *" --format "* && "$*" == *"{{.Image}}"* ]]; then
        if [[ -f "${STATE_FILE}" && "$(<"${STATE_FILE}")" == rollback ]]; then
            printf 'sha256:old\n'
        else
            printf 'sha256:new\n'
        fi
    fi
    exit 0
fi
if [[ "${1:-}" == inspect ]]; then
    if [[ "$*" == *"State.Health"* ]]; then
        printf 'healthy\n'
    elif [[ "$*" == *"{{.Image}}"* ]]; then
        printf 'sha256:new\n'
    fi
    exit 0
fi
if [[ "${1:-}" == image && "${2:-}" == inspect ]]; then
    if [[ "$*" == *"--format"* ]]; then
        printf 'sha256:new\n'
    fi
    exit 0
fi
if [[ "${1:-}" == tag ]]; then
    exit 0
fi
EOF

cat > "${FAKE_BIN}/curl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >> "${CURL_LOG}"
EOF

chmod +x "${FAKE_BIN}/docker" "${FAKE_BIN}/curl"

DOCKER_LOG="${DOCKER_LOG}" \
CURL_LOG="${CURL_LOG}" \
STATE_FILE="${STATE_FILE}" \
PATH="${FAKE_BIN}:${PATH}" \
"${ROOT_DIR}/deploy/server-docker-apply.sh" "${TARGET_DIR}" "sub2api:custom-test" "ba63cf1575" 1 \
> "${TEMP_DIR}/output.log"

grep -Fq 'up -d --no-recreate postgres redis' "${DOCKER_LOG}"
grep -Fq 'exec -T postgres sh -c' "${DOCKER_LOG}"
grep -Fq 'tag sha256:new sub2api:server-backup-' "${DOCKER_LOG}"
grep -Fq 'up -d --no-build --pull never --no-deps --force-recreate sub2api' "${DOCKER_LOG}"
! grep -Fq ' down' "${DOCKER_LOG}"
grep -Fq 'http://127.0.0.1:28080/health' "${CURL_LOG}"
grep -Fxq '    image: ${SUB2API_IMAGE:?SUB2API_IMAGE is required}' "${TARGET_DIR}/.docker-compose.sub2api-image.yml"
grep -Fxq 'SUB2API_IMAGE=sub2api:custom-test' "${TARGET_DIR}/.env"
DATABASE_BACKUP=$(find "${TARGET_DIR}/backups/remote-deploy" -name '*.dump' -print -quit)
test -s "${DATABASE_BACKUP}"
BACKUP_MODE=$(stat -f '%Lp' "${DATABASE_BACKUP}" 2>/dev/null || stat -c '%a' "${DATABASE_BACKUP}")
test "${BACKUP_MODE}" = 600
grep -Fq '服务器 Docker 部署完成。' "${TEMP_DIR}/output.log"

printf 'server docker apply test passed\n'
