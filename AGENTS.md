# AGENTS.md — Flux Media Server

**ОБЯЗАТЕЛЬНОЕ ПРАВИЛО: ВСЕГДА ПИСАТЬ ТОЛЬКО ПО-РУССКИ. НИКОГДА НЕ ИСПОЛЬЗОВАТЬ КИТАЙСКИЙ ЯЗЫК. ЭТО ПРАВИЛО КАСАЕТСЯ ВСЕХ ОТВЕТОВ ПОЛЬЗОВАТЕЛЮ, КОММЕНТАРИЕВ И ЛЮБОГО ТЕКСТА.**

Self-hosted media streaming server: Go backend (Fiber + GORM + SQLite),
React web client и Expo mobile client. Общий код — `packages/shared`.
Легаси-клиент на Flutter удалён из репозитория (2026-12-09): его функции
перенесены в web и mobile. Состояние и открытые задачи по проекту — в
`docs/STATE.md`.

## Структура

```
backend/            Go API, очереди, сканер, SQLite
web/                React 19 + TypeScript + Vite + Mantine + TanStack
mobile/             Expo + expo-router + React Native
packages/shared/    платформенно-нейтральный TS (api, media, query, storage)
docs/               отчёты и решения; docs/superpowers — локальный архив
```

## Команды

### Установка (npm workspaces)

```bash
npm ci                  # один раз из корня; hoist в корневой node_modules
```

Требуется Node `>=22`. TypeScript закреплён на v6, пока typescript-eslint
не поддерживает v7.

Апгрейды, заблокированные upstream (проверено 2026-12-10; не повторять
расследование без новых релизов):

- **TypeScript 7** — typescript-eslint 8.75.0 (latest) требует
  `typescript >=4.8.4 <6.1.0`; canary 8.75.1-alpha.12 — тот же диапазон.
  Ставить TS 7 с обходом peer-проверки нельзя: lint работал бы на
  неподдерживаемом API. Ждём typescript-eslint с `>=6.1`/`^7`.
- **ESLint 10** — typescript-eslint, sonarjs и eslint-config-expo уже
  допускают `^10`, но `eslint-plugin-react` 7.37.5 (latest) объявляет
  `eslint ^3–^9.7` и падает на 10 с
  `contextOrFilename.getFilename is not a function` (проверено
  `--legacy-peer-deps` на web). Ждём релиз плагина с поддержкой 10.
  Canary/next и `--legacy-peer-deps` в постоянной конфигурации не
  используем.

### Backend (`backend/`)

```bash
cd backend
go run ./cmd/server -config configs/config.yaml
go test ./internal/... -count=1       # in-memory SQLite, ffmpeg не обязателен
CGO_ENABLED=1 go build -o flux-server ./cmd/server
```

- Module: `flux`, не `flux-media-server`.
- CGO обязателен для `mattn/go-sqlite3`.
- SQLite WAL, `busy_timeout=15000`, `_txlock=immediate`.
- Go 1.27 (см. `go.mod`).

### Web (`web/`)

```bash
cd web
npm run dev            # Vite :5173, proxy /api → :8080
npm run build          # tsr generate + tsc + vite build + .br/.gz
npm run typecheck
npm run lint           # Biome + ESLint, должен быть чистым
npm run lint:deadcode  # Knip
npm run test           # Vitest
npm run test:e2e       # Playwright, Chromium
npm run size           # size-limit
```

- `src/routeTree.gen.ts` генерируется `tsr`; коммитится.
- PWA service worker `src/sw.ts` обязан сохранять литерал
  `self.__WB_MANIFEST`.
- API same-origin (`/api`), `VITE_API_BASE` не используется.
- Offline/downloads в web не поддерживаются осознанно.

### Статический анализ

```bash
make backend-lint        # golangci-lint (bug/security профиль)
make backend-lint-new    # только изменения от origin/master (CI)
make backend-vulncheck   # govulncheck: достижимые CVE в stdlib/зависимостях
make semgrep             # локальные правила + security/best-practice
make semgrep-deep        # полные наборы Semgrep
make codeql              # локальный CodeQL: Go + web/mobile/shared
make analyze             # Semgrep + CodeQL
```

- golangci-lint ставится `make backend-lint-install` (v2.14.0); профиль
  включает `rowserrcheck`/`sqlclosecheck`, стилевые линтеры выключены.
- `backend/go.mod` закрепляет `toolchain go1.27.4` — он закрывает сетевы́е
  stdlib-CVE 1.27.1; локальные сборки и CI идут через него.
- CodeQL CLI ищется в `~/Apps/codeql/codeql`; пакеты — `~/.cache/codeql-packs`
  или `CODEQL_PACKS`.
- `.golangci.yml` намеренно не включает стилевой шум; стиль — gofmt/gci.
- Semgrep-правила: `.semgrep/rules/flux.yml`; исключения — `.semgrepignore`.
  CI workflow `.github/workflows/security.yml` запускает только `.semgrep/rules`; полные наборы — `make semgrep`.
- Архитектурный линтер: `make deslop`; принятый долг — `.deslop-allow.ts` и `.deslop-allow.go`, новые находки не подавляются.
- CodeQL workflow: `.github/workflows/codeql.yml` (security-extended).

### Shared (`packages/shared/`)

```bash
npm run typecheck -w @flux/shared
npm run lint -w @flux/shared
npm run test -w @flux/shared
```

- Чистый TS без JSX, DOM, React Native и localStorage.
- Рантайм-зависимости: `zod`, `@tanstack/react-query`, `toqr` (QR-матрица).
- Web-модули `src/core/*` — тонкие именованные реэкспорты shared.

### Mobile (`mobile/`)

```bash
cd mobile
npx expo start                 # Expo Go / эмулятор
npm run typecheck
npm run lint
npm run test                   # Vitest: pure-логика, i18n, download index
npm run version:sync           # package.json → app.json + version-code
npm run version:sync -- --check
EXPO_OFFLINE=1 npx expo install --check
npx expo config --type introspect
npx expo export --platform android --output-dir dist
maestro test .maestro/tabs.yaml # нужны Maestro CLI + adb + эмулятор/устройство
```

- `android/` и `ios/` генерируются (`expo prebuild`) и в git не входят.
- Сессия (access/refresh) — только SecureStore; OTP-вход и QR/device-code
  (TV/веб, подтверждение через `/activate`); `AuthGate`
  защищает табы, публичная настройка сервера — `/server` (`app/server.tsx`,
  доступна до входа). Logout очищает query cache, очередь, downloads,
  токены и persisted state.
- Анализаторы: biome (extends web) + `eslint-config-expo` + sonarjs.
- `@flux/shared` — единственный источник API/очереди/lyrics-логики;
  не дублировать fetch-контракты в mobile.
- Поиск и сортировка списков видео/аудио реализованы в mobile 0.1.31, текущий релиз 0.1.53:
  `useVideoList(q, sort)`/`useAudioList(q, sort)`, debounce 300 мс,
  переключатель asc/desc и отдельные пустые состояния.
- Maestro: 22 flow в корневом `.maestro/` (tabs, theme, video, audio, lyrics,
  artists, favorites, search, trash, upload, metadata, downloads и др.).
  Запуск — `make mobile-maestro` (tabs+theme) или
  `make mobile-maestro FLOWS=".maestro/search.yaml"`; нужны поднятый backend
  с debug OTP, установленный APK и включённый эмулятор/устройство. Скрипт
  `scripts/maestro-e2e.sh` выставляет `MAESTRO_OPTS=-Duser.home=<repo>/.maestro-home`
  (в `~` бывает read-only). APK для flow собирается с
  `EXPO_PUBLIC_API_BASE=http://10.0.2.2:8080/api`, иначе после clearState
  открывается пустой `/server`. 2026-12-10 все 18 flow прогнаны локально
  на Android-эмуляторе (базовый прогон дал 6/18 — flow писались под удалённый
  экран «Библиотеки»; после чинок 18/18). Для медиа-flow нужен сид библиотеки
  (`scripts/seed-e2e-media.sh` + `scripts/seed-e2e-collection.py` с
  `SEED_COLLECTION_ID`), для trash — диплинк `flux://collections/<id>`.
  Flow платформонезависимы; для iOS-симулятора
  `PLATFORM=ios` и `SERVER_URL=http://localhost:8080/api`.
  Android TV: 4 flow (`tv-login`, `tv-list`, `tv-video`, `tv-favorites`) на
  AVD из `scripts/create-tv-avd.sh`; вход через QR→OTP (`tv-qr-otp`),
  навигация — `pressKey: Remote Dpad …`. Одиночная `MEDIA_PLAY_PAUSE` в
  эмуляторе не доходит (MediaSession), раздельные `MEDIA_PLAY`/`MEDIA_PAUSE`
  доходят и обрабатываются (`play`/`pause` в `useTVVideoRemote`); в flow
  play/pause — тап, т.к. Maestro раздельные клавиши не умеет.
  Web TV (`?tv=1`) покрыт Playwright: `tv-login`, `tv-video`, `tv-artist`,
  `tv-speed`; для e2e порт 8080 должен быть свободен (иначе незастабленные
  запросы получают реальный 401 и клиент разлогинивается).
  CI `.github/workflows/mobile-e2e.yml` — ручные job'ы: `maestro-android`
  (эмулятор+Metro), `maestro-android-tv` (input `tv`; android-tv AVD через
  `reactivecircus/android-emulator-runner`, release-APK, сид двух видео) и
  `maestro-ios` (input `ios`, macOS). TV- и iOS-job'ы на раннере ещё не
  проверялись. В push/PR не входят. CI `shared-mobile` проверяет
  `expo install --check` и `expo config --type introspect`.
- Dogfood-APK (arm64, ~41 МБ вместо ~92 МБ universal):
  `EXPO_PUBLIC_API_BASE=<url> ORG_GRADLE_PROJECT_reactNativeArchitectures=arm64-v8a ./gradlew assembleRelease`
  из `mobile/android` (JDK 17 + `local.properties` с SDK/NDK локально).
  Release-подпись: `FLUX_KEYSTORE_PATH`, `FLUX_KEYSTORE_PASSWORD`,
  `FLUX_KEY_ALIAS`, `FLUX_KEY_PASSWORD` (без пути остаётся debug-подпись
  для dogfood).
- Self-signed TLS: Android доверяет user-CA через плагин
  `withSelfSignedTrust` (network-security-config); на iOS сертификат сервера
  ставится профилем. Проверка сертификатов не отключается.
- Offline-lyrics: `mobile/src/storage/lyricsCache/*` кеширует текст и перевод;
  сеть — источник правды, кеш — fallback при ошибке запроса.
- Upload-уведомление: `src/upload/uploadNotifications.ts` показывает
  системный прогресс пачки (`expo-notifications`, разрешение
  `POST_NOTIFICATIONS`); очередь остаётся привязанной к экрану.
- **Кеш сборки не чистить.** `GRADLE_USER_HOME` — постоянный
  `mobile/.gradle-home` (gitignored). Запрещено: `gradlew clean`,
  `expo prebuild --clean`, смена `GRADLE_USER_HOME` на временный каталог,
  удаление `.gradle-home`/`android/` без явной необходимости. Любая из
  этих операций — час на пересборку; правило введено пользователем
  2026-12-09. Правка сгенерированного `app/build.gradle` (например,
  `versionCode`) тоже инвалидирует нативные задачи — по возможности
  менять версию через `app.json` + `npm run version:sync`.

## Архитектура

### Backend (`backend/internal/`)

- `app/` — composition root: `app.go` (DI, `New`), `routes.go` (маршруты),
  `middleware.go` (security headers, CORS, body-size, логгер, IP),
  `limiters.go` (бюджеты лимитеров), `background.go` (watcher, сканы,
  чистка токенов, backfill миниатюр), `lifecycle.go` (`Listen`, `Shutdown`),
  `bodylimits.go`, `repositories.go`.
- `config/` — YAML-конфиг и дефолты.
- `handlers/` — Fiber-хендлеры, `response.Error()`/`response.OK()`.
- `services/` — фасад над подпакетами: `auth/` (OTP, JWT), `library/`
  (сканер, watcher, streamer, превью, метаданные файлов, проверки путей и
  диска), `jobs/` (очереди upload/transcode/extract на общем каркасе
  `queue.go`: контракт `Claim → Execute → Finish`, `RequeueStale`, `Stop`,
  клипы, media-loader, импорт), `svcutils/` (recover фоновых задач). Новый
  код импортирует конкретный подпакет напрямую; корневой `services` —
  совместимость.
- `repository/` — доступ к данным; интерфейсы в `repository/interfaces.go`,
  миграции на goose (`repository/migrations/`: идемпотентные Go-версии
  v01…v16 и SQL-baseline v17 через `embed`; формат `schema_migrations`
  сохранён, актуальная версия — `migrations.LatestVersion = 17`); `db.go` —
  bootstrap, `AutoMigrate`, триггеры, индексы.
- `models/` — GORM-модели.
- `models/setting.go`, `repository/setting.go` — key/value-настройки
  инстанса в таблице `settings`; persisted-значение
  (`storage.auto_cleanup_originals`) перекрывает YAML, конфиг остаётся
  fallback'ом.
- `middleware/` — JWT/куки, admin, security headers.
- `email/` — SMTP/OTP.
- `metadata/` — разбор имён и source URL.
- `response/` — JSON-хелперы.

Очереди upload/transcode/extract стартуют после создания каталогов и
валидации `contentDirs`; `Shutdown` отменяет скан/watcher до дренажа HTTP,
затем останавливает импорт, media-loader, обслуживание и очереди, и только
после этого закрывает БД (фоновые задачи защищены `recoverPanic`).

### Web (`web/src/`)

- `features/` — video, audio, player, collections, favorites, upload, admin,
  memes, trash, tv, settings, media.
- `api/` — TanStack Query-хуки и zod-схемы.
- `routes/` — TanStack Router; `/admin` закрыт `beforeLoad`.
- `core/` — реэкспорты `@flux/shared`.
- `locales/` — ru/en; fallback `en`.
- `e2e/` — Playwright, API стабится.

### Mobile (`mobile/`)

- `app/` — expo-router: `(tabs)/{video,audio,memes,settings}`, `index`,
  `login`, `server`, `video/[id]`, `audio/[id]`, `player`,
  `artists/{index,[id]}`, `collections/[id]`, `upload`, `trash`,
  `downloads`, `activate`, `devices`, `media/[id]/edit`.
- `src/auth/` — сессия, logout, `SessionResetProvider`, `AuthGate`.
- `src/api/` — shared `CoreFetcher` + query-хуки: media, favorites,
  collections, progress, lyrics, upload, trash, metadata, cover, extract.
- `src/media/` — `authSource`/`imageSource`, `useAuthImageSource`.
- `src/player/` — `AudioProvider`, `AudioBar`, `VideoPlayer`, очередь,
  прогресс, offline-source.
- `src/downloads/` — `DownloadProvider`, индекс, лимит кеша, экспорт.
- `src/collections/`, `src/artists/`, `src/upload/`, `src/lyrics/` —
  доменная логика и чистые хелперы.
- `src/theme/` — токены и `ThemeProvider`; `src/i18n/` — ru/en.
- `src/components/` — общие экраны, карточки, диалоги, состояния.
- `.maestro/` — 22 UI-flow (18 телефонных + 4 TV, корень репозитория);
  запуск `make mobile-maestro` (2026-12-10 прогнаны локально: 18 телефона
  на bot34 и 4 TV на tv36),
  `.github/workflows/mobile-e2e.yml` — ручные Android- и iOS-прогоны в CI.

### Shared (`packages/shared/src/`)

- `api/` — `apiFetch`/`apiFetchBlob`, `ApiError`, auth-контракт, transport
  (web cookies / mobile Bearer), `RefreshError`.
- `core/` — media-схемы, fetch, format.
- `query.ts`, `storage.ts` — общий query client и `KeyValueStore`.

## Режим файловой системы

Если сессия запущена в read-only, **запрещено пытаться изменять файлы** любыми инструментами: `edit`, `write`, shell-команды, перенаправления, генераторы. Нельзя «проверять, сработает ли» запись и нельзя обходить отказ. Любая правка — только после явного переключения в workspace-write.

## Ключевые паттерны

- Backend-хендлеры принимают `*fiber.Ctx`, репозитории — `c.UserContext()`.
- Конструкторы: `NewXxx(deps) *Xxx`.
- Ошибки API: `response.Error`; ошибки репозитория мапятся `repoError`.
- Растущие списки отдаются через `response.Paginated`
  (`{items,total,limit,offset}`, `limit`/`offset`, потолок
  `response.MaxPageSize`); клиенты разворачивают конверт через shared
  `parsePaged` (принимает и старый массив). UI-пагинация (кнопка
  «Показать ещё», `useInfiniteQuery` + `getNextPageParam` по `total`)
  реализована в web для коллекций, элементов коллекции, произведений,
  франшиз, импорта, originals/transcodes; в mobile — для медиа
  (`useVideoList`/`useAudioList`/`useImageList`), произведений, франшиз,
  элементов коллекции, originals/transcodes (общий хелпер
  `mobile/src/api/infinite.ts`), а также пикеров (`UploadDestination`,
  `AddToCollectionSheet` — те же infinite-хуки и `onEndReached`);
  горизонтальные ряды остаются на первой странице.
- Превью и обложки медиа: колонок `thumbnail_url`/`cover_url` в БД больше
  нет (миграция v16). Адрес — производное от id (`/api/media/<id>/thumb`,
  `/api/media/<id>/cover`), клиенты строят его сами, а наличие файла
  отдают вычисляемые `has_thumbnail`/`has_cover` (заполняет
  `MediaHandler` одним `filepath.Glob` по каталогу превью).
- Web-запросы — только через `apiFetch`/`apiFetchBlob`; сырой `fetch` в
  компонентах запрещён (кроме транспорта).
- Mobile-токены (access/refresh) — только SecureStore; `AuthGate` защищает
  табы (включая Settings), публичная настройка сервера — `/server`.
- Mobile-запросы — через shared `apiFetch`/`CoreFetcher`; очередь, progress
  и lyrics-логика не дублируются в mobile.
- Shared не импортирует React/DOM/RN; платформенные различия — через
  `AuthTransport`/`KeyValueStore`. Контракты и чистая логика trash/cover/
  metadata/upload/downloads живут в `packages/shared/src/api|core`; XHR,
  FileSystem, SecureStore, React Query hooks и UI остаются в клиентах.

## Версионирование

- `backend/`: patch в `backend/cmd/server/main.go` (`1.0.x`).
- `web/`: patch в `web/package.json` (`0.x.y`).
- `mobile/`: patch в `mobile/package.json`; `app.json` и `mobile/version-code`
  синхронизируются `npm run version:sync`, CI проверяет `--check`.
- `packages/shared/`: `0.x.y`; patch на совместимые изменения, minor на
  ломающие транспорт/модели. При бампе обновить зависимости web/mobile и
  `package-lock.json`.
- Версия backend отдаётся `GET /api/health` (`version`) и видна в настройках.

## Конфиг и Docker

- Конфиг: `backend/configs/config.yaml` (fallback `$CONFIG_PATH`), пример —
  `config.example.yaml`.
- `auth.jwt_secret` ≥32 символов; `debug + allow_unknown_email` возвращает OTP
  в ответе.
- `server.trusted_proxies` — CIDR/IP прокси, от которых принимается XFF.
- Docker-контекст — корень репо: `cd backend && docker compose up -d`.
- Внутри контейнера порт `8080`; host — `${HOST_PORT:-8095}`.
- Данные: `/app/data`; медиа — каталог библиотеки (rw), конфиг монтируется ro.
- Образ включает ffmpeg/ca-certificates и собранный web (`/app/web`,
  включается `web_dist`).

## Честность отчётов

- Запрещено утверждать, что фича реализована, без проверки в коде и тестах.
- Запрещено выдавать план или обещание за выполненную работу.
- Если что-то не сделано, сломано или не проверено — прямо писать:
  «не сделано», «не проверено», «не воспроизвёл».
- В отчёте указывать только то, что подтверждено кодом, тестом, логом или
  скриншотом.
- Нельзя скрывать пропущенные пункты и нельзя дополнять список догадками.
- Если реализация заблокирована внешним API/данными — указать конкретную
  блокировку.

## Проверки перед коммитом

```bash
(cd backend && go test ./internal/... -count=1)
(cd web && npm run typecheck && npm run lint && npm run test && npm run lint:deadcode)
npm run test -w @flux/shared
npm run typecheck -w mobile && npm run lint -w mobile && npm run test -w mobile
(cd mobile && EXPO_OFFLINE=1 npx expo install --check && npx expo config --type introspect)
```

E2E и production build — перед крупными изменениями web. Mobile E2E —
ручной workflow `mobile-e2e.yml`; 22 Maestro-flow (включая 4 TV) лежат в
`.maestro/`, но требуют эмулятора/устройства и в обычный CI не входят.

## Документация

- `README.md` — быстрый старт и обзор.
- `AGENTS.md` — этот файл.
- `docs/README.md` — индекс документов.
- `docs/STATE.md` — **единственный файл состояния и открытых задач**
  (что сделано, что осталось, как проверять, решения, грабли).
  Планы и handoff'ы предыдущих циклов удалены: история — в git.
- `docs/review-2026-11-09.md` — итоговый отчёт ревью и журнал.
- `docs/fixes-2026-11-25.md` — исправления по ревью 2026-11-25.
- `docs/mobile-release-notes-2026-11-11.md` — release notes mobile.

## База знаний проекта (Project Wiki)

В проекте ведётся локальная вики в папке `docs/wiki/` (оглавление в
`docs/wiki/wiki/index.md`). Это главный источник правды об архитектуре и
бизнес-логике.

- Оглавление **не хранится в git** — оно генерируется из frontmatter страниц.
  Перед чтением перегенерируйте его:
  `python3 docs/wiki/bin/generate-index.py`.
- Страницы лежат плоско в `docs/wiki/wiki/pages/`, неизменяемые снимки
  источников — в `docs/wiki/raw/`, правила вики (категории, стиль ссылок,
  цитирование, гейты) — в `docs/wiki/SCHEMA.md`.

### Обязательный порядок работы:

1. **Перед любой задачей (поиск, рефакторинг, новая фича):** прочитай
   `docs/STATE.md` (состояние и что осталось), затем проверь
   `docs/wiki/wiki/index.md` и релевантные страницы вики (или используй
   скилл `wiki-query`), прежде чем сканировать кодовую базу целиком.
2. **Если меняешь код:** после завершения задачи обязательно обнови затронутые
   страницы вики с помощью скилла `wiki-update`.
3. **Если модуля ещё нет в вики:** перед внесением крупных изменений изучи модуль
   и добавь его описание через скилл `wiki-ingest`.
