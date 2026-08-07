#!/usr/bin/env bash

set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
TEMP_DIR=$(mktemp -d)
trap 'rm -rf "${TEMP_DIR}"' EXIT

TARGET_DIR="${TEMP_DIR}/target"
FAKE_BIN="${TEMP_DIR}/bin"
DOCKER_LOG="${TEMP_DIR}/docker.log"
CURL_LOG="${TEMP_DIR}/curl.log"
mkdir -p "${TARGET_DIR}" "${FAKE_BIN}"
touch "${TARGET_DIR}/.env"
printf 'services:\n  sub2api: {}\n  postgres: {}\n  redis: {}\n' > "${TARGET_DIR}/docker-compose.yml"

cat > "${FAKE_BIN}/docker" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >> "${DOCKER_LOG}"

if [[ "${1:-}" == "info" ]]; then
    exit 0
fi
if [[ "${1:-}" == "image" && "${2:-}" == "inspect" ]]; then
    exit 0
fi
if [[ "${1:-}" == "inspect" ]]; then
    printf 'healthy\n'
    exit 0
fi
if [[ "${1:-}" == "compose" ]]; then
    for argument in "$@"; do
        case "${argument}" in
            */.docker-compose.local-source.yml)
                cp "${argument}" "${OVERRIDE_CAPTURE}"
                ;;
        esac
    done
    if [[ "$*" == *" config --services"* ]]; then
        printf 'postgres\nredis\nsub2api\n'
    elif [[ "$*" == *" exec -T postgres "* ]]; then
        printf 'fake-postgres-backup\n'
    elif [[ "$*" == *" ps -q sub2api"* ]]; then
        printf 'container-id\n'
    elif [[ "$*" == *" port sub2api 8080"* ]]; then
        printf '0.0.0.0:28080\n'
    elif [[ "$*" == *" ps" ]]; then
        printf 'sub2api healthy\n'
    fi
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
OVERRIDE_CAPTURE="${TEMP_DIR}/override.yml" \
PATH="${FAKE_BIN}:${PATH}" \
SUB2API_LOCAL_TARGET_DIR="${TARGET_DIR}" \
SUB2API_LOCAL_HEALTH_TIMEOUT_SECONDS=1 \
"${ROOT_DIR}/deploy/local-docker-deploy.sh" > "${TEMP_DIR}/output.log"

grep -Fq 'build -t sub2api:local' "${DOCKER_LOG}"
grep -Fq 'tag sub2api:local sub2api:local-backup-' "${DOCKER_LOG}"
grep -Fq 'up -d --no-recreate postgres redis' "${DOCKER_LOG}"
grep -Fq 'up -d --no-build --pull never --no-deps --force-recreate sub2api' "${DOCKER_LOG}"
grep -Fq 'exec -T postgres sh -c' "${DOCKER_LOG}"
grep -Fq 'http://127.0.0.1:28080/health' "${CURL_LOG}"
grep -Fxq '    image: sub2api:local' "${TEMP_DIR}/override.yml"
grep -Fxq '    pull_policy: never' "${TEMP_DIR}/override.yml"
DATABASE_BACKUP=$(find "${TARGET_DIR}/backups/local-deploy" -name '*.dump' -print -quit)
test -s "${DATABASE_BACKUP}"
BACKUP_MODE=$(stat -f '%Lp' "${DATABASE_BACKUP}" 2>/dev/null || stat -c '%a' "${DATABASE_BACKUP}")
test "${BACKUP_MODE}" = '600'
grep -Fq '本地生产预演部署完成。' "${TEMP_DIR}/output.log"

printf 'local docker deploy test passed\n'
