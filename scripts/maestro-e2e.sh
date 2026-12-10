#!/usr/bin/env bash
# Maestro E2E по mobile: запуск flow против уже поднятого backend.
#
# Требуется:
#   * Maestro CLI в PATH (`maestro --version`);
#   * установленный APK app.lib.flux на запущенном эмуляторе/устройстве;
#   * backend, доступный с устройства по SERVER_URL (для Android-эмулятора
#     это http://10.0.2.2:8080/api), с debug OTP (debug: true) — flow
#     вытаскивают код из экрана входа;
#   * для медиа-зависимых flow — подготовленная библиотека.
#
# Примеры:
#   scripts/maestro-e2e.sh                       # tabs + theme
#   scripts/maestro-e2e.sh .maestro/tabs.yaml
#   SERVER_URL=http://192.168.1.10:8095/api scripts/maestro-e2e.sh .maestro/search.yaml
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SERVER_URL="${SERVER_URL:-http://10.0.2.2:8080/api}"
MAESTRO="${MAESTRO:-maestro}"
# Пусто — автоопределение по подключённому устройству; ios/android — явно.
PLATFORM="${PLATFORM:-}"

# ~/.maestro в песочнице/на CI может быть read-only: зависимости CLI живут
# в workspace-каталоге (gitignored) и переживают запуски.
mkdir -p "$ROOT/.maestro-home"
export MAESTRO_OPTS="-Duser.home=$ROOT/.maestro-home ${MAESTRO_OPTS:-}"

if ! command -v "$MAESTRO" >/dev/null 2>&1; then
	echo "maestro CLI не найден в PATH" >&2
	exit 1
fi

mapfile -t DEFAULT_FLOWS < <(printf '%s\n' "$ROOT/.maestro/tabs.yaml" "$ROOT/.maestro/theme.yaml")
if [ "$#" -gt 0 ]; then
	FLOWS=("$@")
else
	FLOWS=("${DEFAULT_FLOWS[@]}")
fi

echo "SERVER_URL=$SERVER_URL"
echo "flows: ${FLOWS[*]}"
if [ -n "$PLATFORM" ]; then
	"$MAESTRO" test -p "$PLATFORM" -e SERVER_URL="$SERVER_URL" "${FLOWS[@]}"
else
	"$MAESTRO" test -e SERVER_URL="$SERVER_URL" "${FLOWS[@]}"
fi
