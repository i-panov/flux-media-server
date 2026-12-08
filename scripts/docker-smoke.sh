#!/usr/bin/env bash
# scripts/docker-smoke.sh — Docker smoke-тест API-образа Flux.
#
# Закрывает пробел docker-job в .github/workflows/ci.yml: там только
# build + healthcheck. Здесь полный цикл:
#   сборка → старт → /api/health (+ поле version) →
#   OTP-вход (debug) → upload картинки → ожидание задания →
#   стрим первого байта (Range) → стоп.
# Порты: host ${HOST_PORT:-8095} → контейнер 8080
# (как backend/docker-compose.yaml: "127.0.0.1:${HOST_PORT:-8095}:8080").
#
# Осознанные упрощения (см. Task 5.16):
# - Одиночный `docker run`, а не compose: backend/docker-compose.yaml
#   тянет media-loader/redis и требует MEDIA_PATH в backend/.env —
#   для smoke достаточно одного API-контейнера, как в CI docker-job.
# - Без CI-привязки: в среде разработки нет docker-демона, прогон
#   не выполнен; docker-job уже покрывает build+healthcheck. Привязку
#   (шаг в docker-job) — отдельным изменением после первого зелёного
#   ручного прогона.
#
# Использование:
#   ./scripts/docker-smoke.sh [--keep] [--host-port 8095] [--image flux-smoke]
# Зависимости: docker, curl, python3, base64. Сеть для образа не нужна
# (кроме базовых слоёв при первой сборке).

set -euo pipefail

HOST_PORT="${HOST_PORT:-8095}"
IMAGE="flux-smoke"
CONTAINER="flux-smoke"
EMAIL="smoke@example.com"
KEEP=0

while [[ $# -gt 0 ]]; do
	case "$1" in
		--keep) KEEP=1; shift ;;
		--host-port) HOST_PORT="$2"; shift 2 ;;
		--image) IMAGE="$2"; shift 2 ;;
		*) echo "unknown flag: $1" >&2; exit 2 ;;
	esac
done

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP="$(mktemp -d)"
BASE="http://127.0.0.1:${HOST_PORT}"

cleanup() {
	if [[ "$KEEP" -eq 0 ]]; then
		docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
		rm -rf "$TMP"
	else
		echo "KEEP: container=$CONTAINER tmp=$TMP"
	fi
}
trap cleanup EXIT

log() { echo "==> $*" >&2; }
jget() { python3 -c "import json,sys; print(json.load(sys.stdin)$1)"; }

# 1. Сборка образа (контекст — корень репо, как backend/docker-compose.yaml).
log "build image $IMAGE"
docker build -f "$ROOT/backend/Dockerfile" -t "$IMAGE" "$ROOT"

# 2. Smoke-конфиг из example: debug+allow_unknown_email возвращают OTP
# в ответе (как в mobile-e2e.yml); сканер выключен, чтобы не мешал.
log "prepare smoke config"
sed -e 's|jwt_secret: .*|jwt_secret: "docker-smoke-jwt-secret-0123456789-abcdef"|' \
	-e 's|^  debug: false|  debug: true|' \
	-e 's|^  allow_unknown_email: false|  allow_unknown_email: true|' \
	-e 's|^  cors_origins: ""|  cors_origins: "http://127.0.0.1"|' \
	-e 's|^  enabled: true|  enabled: false|' \
	-e 's|^  watch_enabled: true|  watch_enabled: false|' \
	"$ROOT/backend/configs/config.example.yaml" > "$TMP/flux-smoke-config.yaml"

# 3. Старт: SQLite живёт в анонимном VOLUME /app/data, наружу только порт.
log "start container on host port $HOST_PORT"
docker run -d --name "$CONTAINER" -p "127.0.0.1:${HOST_PORT}:8080" \
	-v "$TMP/flux-smoke-config.yaml:/app/configs/config.yaml:ro" \
	"$IMAGE" >/dev/null

# 4. /api/health + поле version (бэкенд-версия видна в Настройках).
log "wait for /api/health"
HEALTH=""
for _ in $(seq 1 60); do
	if HEALTH="$(curl -fsS "$BASE/api/health" 2>/dev/null)"; then
		break
	fi
	sleep 2
done
if [[ -z "${HEALTH:-}" ]]; then
	echo "backend did not become healthy" >&2
	docker logs "$CONTAINER" >&2 || true
	exit 1
fi
VERSION="$(echo "$HEALTH" | jget "['data']['version']")"
if [[ -z "$VERSION" || "$VERSION" == "None" ]]; then
	echo "healthcheck without version: $HEALTH" >&2
	exit 1
fi
log "health ok, version=$VERSION"

# 5. Debug-OTP вход: первый пользователь пустого инстанса — админ,
# upload требует requireAdmin (см. app.go: registerRoutes/media.Post).
log "otp login as $EMAIL"
CODE="$(curl -fsS -X POST "$BASE/api/auth/request-code" \
	-H 'Content-Type: application/json' \
	-d "{\"email\":\"$EMAIL\"}" | jget "['data']['code']")"
TOKEN="$(curl -fsS -X POST "$BASE/api/auth/verify-code" \
	-H 'Content-Type: application/json' \
	-d "{\"email\":\"$EMAIL\",\"code\":\"$CODE\"}" | jget "['data']['token']")"
if [[ -z "$TOKEN" || "$TOKEN" == "None" ]]; then
	echo "otp login failed" >&2
	exit 1
fi
log "login ok"

# 6. Upload: минимальный валидный PNG 1x1, без ffmpeg/convert.
echo 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==' \
	| base64 -d > "$TMP/pixel.png"
log "upload pixel.png"
JOB="$(curl -fsS -X POST "$BASE/api/media/upload" \
	-H "Authorization: Bearer $TOKEN" \
	-F 'media_type=image' -F "file=@$TMP/pixel.png;type=image/png" \
	| jget "['data']['job_id']")"
log "upload accepted, job_id=$JOB"

# 7. Ожидание задания: queued/processing → done|duplicate (иначе fail).
MEDIA_ID=""
for _ in $(seq 1 60); do
	STATUS_JSON="$(curl -fsS "$BASE/api/media/uploads/$JOB" \
		-H "Authorization: Bearer $TOKEN")"
	STATUS="$(echo "$STATUS_JSON" | jget "['data']['status']")"
	case "$STATUS" in
		queued|processing) sleep 2 ;;
		done)
			MEDIA_ID="$(echo "$STATUS_JSON" | jget "['data']['media']['id']")"
			break ;;
		duplicate)
			MEDIA_ID="$(echo "$STATUS_JSON" | jget "['data']['duplicate']['id']")"
			break ;;
		*)
			echo "upload job failed: $STATUS_JSON" >&2
			exit 1 ;;
	esac
done
if [[ -z "$MEDIA_ID" || "$MEDIA_ID" == "None" ]]; then
	echo "upload job did not finish in time (job $JOB)" >&2
	exit 1
fi
log "upload done, media_id=$MEDIA_ID"

# 8. Стрим первого байта: Range → 206 (файл в десятки байт — тоже 206).
log "stream media $MEDIA_ID"
HTTP_CODE="$(curl -sS -o "$TMP/stream.bin" -w '%{http_code}' \
	"$BASE/api/media/$MEDIA_ID/stream" \
	-H "Authorization: Bearer $TOKEN" -H 'Range: bytes=0-0')"
if [[ "$HTTP_CODE" != "206" && "$HTTP_CODE" != "200" ]]; then
	echo "stream failed: HTTP $HTTP_CODE" >&2
	exit 1
fi
if [[ ! -s "$TMP/stream.bin" ]]; then
	echo "stream returned empty body" >&2
	exit 1
fi
log "stream ok (HTTP $HTTP_CODE, $(wc -c < "$TMP/stream.bin") bytes)"

log "docker smoke PASSED (version=$VERSION media_id=$MEDIA_ID)"
