#!/usr/bin/env bash
# Кладёт медиафикстуру в каталог видео локального стенда Maestro.
# Сканер должен быть включён (scanner.enabled: true) и backend перезапущен:
# скан идёт на старте, ffprobe для метаданных опционален.
#
#   scripts/seed-e2e-media.sh                       # backend/data/e2e-tmp/video
#   scripts/seed-e2e-media.sh /path/to/video-dir
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEST="${1:-$ROOT/backend/data/e2e-tmp/video}"
SOURCE="$ROOT/web/e2e/fixtures/video.mp4"

mkdir -p "$DEST"
cp "$SOURCE" "$DEST/Maestro Test Video.mp4"
echo "фикстура скопирована: $DEST/Maestro Test Video.mp4"
echo "перезапусти backend с scanner.enabled: true — скан добавит видео в библиотеку"
