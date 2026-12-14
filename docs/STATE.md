# STATE — Flux Media Server

Единственный файл «где мы и что дальше». Всё остальное в `docs/` —
исторические отчёты и release notes; планы и handoff'ы прошлых циклов
удалены (история в git). База знаний — вики в `docs/wiki/` (перед чтением:
`python3 docs/wiki/bin/generate-index.py`).

## 1. Что это и как поднять

Self-hosted медиа-сервер: Go-бэкенд (Fiber + GORM + SQLite, CGO), web-клиент
(React 19 + Mantine + TanStack), mobile (Expo + expo-router) и общий
`packages/shared` с контрактами для обоих клиентов.

```bash
npm ci                                   # один раз из корня
cd backend && go run ./cmd/server -config configs/config.yaml   # :8080
cd web && npm run dev                    # :5173, proxy /api → :8080
cd backend && docker compose up -d       # прод-путь, host :${HOST_PORT:-8095}
```

Локальный Go: `export PATH=/usr/local/go/bin:$PATH GOTOOLCHAIN=local` —
иначе `go` пытается скачать toolchain и падает без сети.

## 2. Состояние на 2026-12-14

- Ветка `master`, HEAD `ad51c67`, всё запушено, дерево чистое.
- Версии: backend **1.0.44**, web **0.1.54**, mobile **0.1.54**
  (versionCode 72), shared **0.2.0**.
- Гейты зелёные: backend 13 пакетов, shared 183 теста, web 252 теста
  (`lint` без ошибок и предупреждений, `knip` чист), mobile 383 теста,
  `golangci-lint` 0 issues, `gofmt`/`go vet` чисто.

## 3. Что сделано (крупными блоками)

Подробности — на страницах вики, здесь только навигация:

- Бэкенд: composition root в `internal/app`, подпакеты `services`
  (`auth`, `library`, `jobs`, `svcutils`), репозитории и ad-hoc миграции —
  [mod-backend](wiki/wiki/pages/mod-backend.md),
  [dec-sqlite-cgo](wiki/wiki/pages/dec-sqlite-cgo.md).
- Контракт API, авторизация по JWT-кукам и device-code вход —
  [api-surface](wiki/wiki/pages/api-surface.md),
  [api-auth-device](wiki/wiki/pages/api-auth-device.md),
  [flow-device-code-auth](wiki/wiki/pages/flow-device-code-auth.md).
- Пагинация растущих списков (`response.Paginated` + `parsePaged`) и
  UI-пагинация в web и mobile —
  [api-surface](wiki/wiki/pages/api-surface.md),
  [mod-web](wiki/wiki/pages/mod-web.md),
  [mod-mobile](wiki/wiki/pages/mod-mobile.md).
- Превью и обложки: колонки `thumbnail_url`/`cover_url` удалены миграцией
  v16, наличие файла отдают `has_thumbnail`/`has_cover` —
  [mod-backend](wiki/wiki/pages/mod-backend.md).
- Безопасность и статический анализ: write-лимитеры, CORS, проверки путей,
  `golangci-lint`/`govulncheck`/CodeQL/Semgrep/deslop —
  [dec-write-limiter](wiki/wiki/pages/dec-write-limiter.md),
  [dec-static-analysis](wiki/wiki/pages/dec-static-analysis.md).
- Клиенты: web (без offline осознанно —
  [dec-web-no-offline](wiki/wiki/pages/dec-web-no-offline.md)), mobile
  (паритет с удалённым Flutter закрыт), общий слой —
  [mod-web](wiki/wiki/pages/mod-web.md),
  [mod-mobile](wiki/wiki/pages/mod-mobile.md),
  [dec-shared-first](wiki/wiki/pages/dec-shared-first.md).

## 4. Что осталось (по приоритету)

### 4.1. Общий каркас очередей — главный долг backend

Upload, extract и transcode независимо повторяют цикл: воркер, sweep,
восстановление после рестарта, отмена, `Stop`.

Файлы: `services/jobs/{upload_queue,extract,transcode_scheduler,transcode_worker}.go`,
тесты `*_test.go` рядом.

1. Специфицировать контракт `Claim → Execute → Finish` + `RequeueStale`
   (что делать с `processing` после падения) + `Stop` (дренаж без потери).
2. Вынести каркас в `services/jobs/queue.go` — без доменных ветвлений.
3. Переводить по одной: `extract` → `transcode` → `upload`, после каждой
   `go test ./internal/services/jobs -race`.
4. Ручная проверка рестарта: сервер → заливка/нарезка → `kill -9` →
   подъём. Задача не должна пропасть или задвоиться.

Не трогать `transcode_plan.go`/`transcode_ffmpeg.go` — это ffmpeg.

### 4.2. Библиотека миграций

16 ad-hoc версий в `repository/migrations/` (`runVersion` +
`schema_migrations`, `LatestVersion = 16`).

1. Выбрать библиотеку (ориентир goose): SQL через `embed`, без CLI, SQLite.
2. Baseline — одна миграция с текущей схемой; существующие установки
   получают её как применённую, чистая БД применяет с нуля.
3. Перенести `v01`…`v16`, сохранив номера и идемпотентность
   (`tableHasColumn`/`dropColumnIfExists` уже есть).
4. Прогнать чистую и легаси-БД (`repository/metadata_legacy_test.go`).

Down-миграций нет и не планируется: откат — из бэкапа.

### 4.3. Device-smoke mobile (Task 25 открыт)

Проверено статически и юнит-тестами, на устройстве — нет: вход (OTP и
QR/device-code) и перезапуск, видео (play/seek/скорость/fullscreen/PiP),
аудио в фоне и на lock screen (artwork из
`mobile/src/player/lockScreenArtwork.ts`), offline (скачивание,
проигрывание, экспорт), загрузка (picker, очередь, прогресс, retry,
уведомление), коллекции, корзина, настройки.

Нужен эмулятор/устройство с доступным backend (`EXPO_PUBLIC_API_BASE`);
APK собирает `make mobile-maestro`.

### 4.4. Maestro-job'ы в CI

`.github/workflows/mobile-e2e.yml` (`maestro-android`, `maestro-android-tv`,
`maestro-ios`) на раннере не запускались. Локально 22 flow зелёные
(18 телефонных на bot34, 4 TV на tv36).

### 4.5. iOS-края

Keychain переживает `clearState`; PiP и background audio требуют
dev/release-сборки (в Expo Go не работают); security-scoped URL при выборе
файлов из «Файлов»; категория audio session.

### 4.6. TV: реальное железо

Android TV покрыт 4 flow только на эмуляторе `tv36`; поведение реального
пульта не подтверждено (раздельные `MEDIA_PLAY`/`MEDIA_PAUSE` в эмуляторе
доходят, одиночная `MEDIA_PLAY_PAUSE` — нет). Fire TV не проверялся.
Web-TV (`?tv=1`) покрыт Playwright, на реальном ТВ-браузере не открывался.

### 4.7. Загрузка в фоне (mobile, вариант B)

Очередь привязана к экрану: уход отменяет пачку. Нужен Android
foreground-service — отдельная задача.

### 4.8. Пагинация пикеров mobile

`UploadDestination` и `AddToCollectionSheet` берут первую страницу. При
>50 произведениях часть списка не видна; лечится теми же `*Page`-хуками и
`onEndReached`.

### 4.9. Проверки, которые локально не запускались

`make semgrep` (нет Semgrep), `make codeql` (идёт в CI),
`make backend-vulncheck` (нужна сеть до proxy.golang.org),
Playwright e2e (нужен свободный :8080), Maestro (нужен эмулятор + APK).
Перед релизом закрывает CI.

## 5. Как проверять

```bash
(cd backend && go test ./internal/... -count=1)
(cd backend && go test ./internal/services/... -race)
make backend-lint && make deslop
npm run typecheck -w @flux/shared && npm run lint -w @flux/shared && npm run test -w @flux/shared
(cd web && npm run typecheck && npm run lint && npm run test && npm run lint:deadcode)
npm run typecheck -w mobile && npm run lint -w mobile && npm run test -w mobile
(cd mobile && npm run version:sync -- --check)
```

E2E и production build — перед крупными изменениями web. Вики:
`python3 docs/wiki/bin/generate-index.py` после правок страниц.

## 6. Решения, которые нельзя переобсуждать без повода

1. Таблица `metadata` в старых БД остаётся: `DROP TABLE metadata` валит
   вставку в `media` (внешний ключ), закреплено тестом
   `repository/metadata_legacy_test.go`.
2. `thumbnail_url`/`cover_url` удалены (v16); признак — вычисляемые
   `has_thumbnail`/`has_cover`, адрес строит клиент.
3. Двойного кодирования клипов нет: H.264/yuv420p + AAC в MP4,
   классификатор даёт `NormalizeDirect`.
4. `works.title_norm` + уникальный индекс отклонены: одинаковые названия
   легитимны.
5. Фильм в двух сериях фильмов — не баг.
6. `GET /api/trash` — свой конверт, не `Paginated`.
7. `parsePaged` принимает и конверт, и старый массив — не ломать.

## 7. Грабли окружения

- **Миграции необратимы** — перед апгрейдом сервера копировать `flux.db`.
- **Тесты бэкенда** — из `backend/`, иначе «directory prefix internal».
- **Кеш мобильной сборки не чистить:** `GRADLE_USER_HOME` —
  `mobile/.gradle-home`; запрещены `gradlew clean`,
  `expo prebuild --clean`, временный `GRADLE_USER_HOME`.
- **`frontend/`** в корне — пользовательский каталог, не трогать.
- **Версия backend** — patch в `backend/cmd/server/main.go` при коммите,
  затрагивающем `backend/`.
- **`docs/wiki/wiki/index.md`** gitignored — только генератор, руками не
  править.
- **deslop:** новые находки не подавлять, allow-файлы — только принятый
  долг.
- **E2E для web** требует свободный порт 8080: поднятый backend даёт
  реальные 401 и клиент разлогинивается.
