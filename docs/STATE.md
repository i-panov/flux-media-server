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

## 2. Состояние на 2026-12-24

- Ветка `master`; изменения этого цикла (каркас очередей, goose-миграции,
  пикеры mobile) закоммичены и запушены.
- Версии: backend **1.0.49**, web **0.1.60**, mobile **0.1.63**
  (versionCode 81), shared **0.3.0**.
- Гейты зелёные: backend 13 пакетов, shared 193 теста, web 260 тестов
  (`lint` без ошибок и предупреждений, `knip` чист), mobile 408 тестов,
  `golangci-lint` 0 issues, `gofmt`/`go vet` чисто.
- Аудио-плейлисты и целостность стриминга (2026-12-17): «Избранное» —
  отдельный плейлист-экран (`/audio/favorites` в web и mobile), клик в нём
  запускает очередь из всех избранных; основной каталог показывает все
  треки, включая избранные. Стриминг экранирует путь для `SendFile`
  (имена с `%`, `#`, `?`), а media-loader сохраняет импортированное аудио
  сразу в `audio_path`, не оставляя его в `originals`; существовавшие
  записи с путями из `originals` и `%20` перенесены/исправлены в данных.
- Signed stream URL (backend 1.0.47, mobile 0.1.59): нативный
  `AudioPlaylist` получает короткоживущие HMAC-URL `/api/stream/{id}`
  вместо Bearer-заголовков; JS держит окно `[prev?, current, next1, next2]`,
  подписанные URL в кэше с запасом по TTL, offline — локальные `file://`.
  `SignedStream` проверяет существование пользователя `uid` и живую
  сессию устройства `sid` (logout/revoke устройства закрывают ссылки сразу),
  поэтому удаление пользователя тоже закрывает доступ сразу, а не по `exp`.
  На iOS при обрезке головы окна — полная пересборка с `pendingSeek`
  (remove до текущего пересобирает `AVQueuePlayer`); на Android —
  инкрементально. Прокси перед backend не должен логировать query
  для `/api/stream/` (подпись живёт в URL до `exp`).
- Правки по ревью 2026-12-18 (backend 1.0.49, shared 0.3.0, web 0.1.59,
  mobile 0.1.62): recovery окна AudioPlaylist не зацикливается и не
  применяется к новому треку, `forceReload` переподписывает URL, таймер
  ротации подписей хвоста окна, сохранение `pendingSeek`, внешняя пауза не
  отменяется sync, история «Назад» пушится, гонка прогресса при нативном
  переходе закрыта, `saveMediaFile` проверяет HTTP-статус и чистит staging
  (mobile); web-кнопка скачивания идёт через `signStreams`, ТВ-фокус
  «Избранного», fallback имени файла, ошибка refetch не скрывает список;
  backend: signed URL привязан к сессии устройства, media-loader публикует
  без перезаписи/резервирует путь/нормализует Content-Type; shared:
  чанкинг `signStreams` по 8 и `Partial`-результат, `parseWebVtt` не падает
  на битых numeric-сущностях; тесты и вики обновлены.

- Дизайн-полировка по Open UI (2026-12-24, web 0.1.60, mobile 0.1.63/81):
  motion-токены + reduced-motion (CSS `prefers-reduced-motion` и
  `AccessibilityInfo.isReduceMotionEnabled`), hover/pressed на карточках,
  heart-pop и статус-анимации, EmptyState в web/mobile и скелетоны сеток
  без layout shift, `AppSheet` (slide-up, safe-area, скролл, группы действий)
  на mobile, тач-таргеты 44px, токенизация backdrop/цветов, confirm-модалка
  отзыва устройства, active-индикаторы в навигации, цикл темы
  auto/light/dark, sticky-бар компактного плеера в web, адаптивная обложка
  плеера mobile, long-press меню действий на карточках/строках.
  Playwright: touch, keyboard и reduced-motion сценарии в
  `web/e2e/design.spec.ts` (3 passed); `video`/`memes`/`settings`/`player`/`audio` e2e зелёные (29 passed).
  Дополнительно закрыты остальные EmptyState/ErrorState (сериалы, франшизы,
  артист, коллекции, очередь, админ-таблицы), все mobile bottom-sheet'ы
  (`AudioQueueSheet`, `TagsSheet`, `ChangeCoverSheet`, `AddToCollectionSheet`,
  `BulkTagsSheet`, `ClipSheet`) переведены на `AppSheet`; полный плеер mobile
  получил sticky-заголовок с транспортом/текстом и адаптивную обложку,
  `AudioPlayerControls` — карточную группировку, web — Card-хиро, бейдж
  «Сейчас играет», избранное и адаптивный мини-плеер. Mobile: проверки
  reduced-motion/touch-токенов в `motion.test.ts` и `appSheetMotion.test.ts`
  (408 тестов); проверка на устройстве/эмуляторе не запускалась (эмулятор
  занят другим агентом).

## 3. Что сделано (крупными блоками)

Подробности — на страницах вики, здесь только навигация:

- Бэкенд: composition root в `internal/app`, подпакеты `services`
  (`auth`, `library`, `jobs`, `svcutils`), репозитории —
  [mod-backend](wiki/wiki/pages/mod-backend.md).
- Очереди upload/transcode/extract переведены на общий каркас
  `services/jobs/queue.go`: `Claim → Execute → Finish`, recover паники,
  `RequeueStale`/восстановление после рестарта, `Stop` (при остановке задание
  возвращается в queued), sweep терминальных; доменные ветвления остались в
  конкретных очередях. Тесты — `queue_test.go` и существующие persistence/
  recovery-тесты, `go test ./internal/services/jobs -race` зелёный.
- Миграции переведены на `github.com/pressly/goose/v3` без CLI: Go-версии
  v01…v16 сохранены с номерами и идемпотентностью, SQL-baseline v17 через
  `embed` создаёт текущую схему с нуля, существующие установки помечают его
  применённым без выполнения SQL; `schema_migrations` прежнего формата
  сохранена кастомным `goose.Store` — [dec-sqlite-cgo](wiki/wiki/pages/dec-sqlite-cgo.md).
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
- Пагинация пикеров mobile: `UploadDestination` (произведения, франшизы)
  и `AddToCollectionSheet` переведены на infinite-хуки и `FlatList` с
  `onEndReached`; коллекции фильтруются по типу после дозагрузки страниц.

## 4. Что осталось (по приоритету)

### 4.1. Device-smoke mobile (Task 25 открыт)

Проверено статически и юнит-тестами, на устройстве — нет: вход (OTP и
QR/device-code) и перезапуск, видео (play/seek/скорость/fullscreen/PiP),
аудио в фоне и на lock screen (artwork из
`mobile/src/player/lockScreenArtwork.ts`), offline (скачивание,
проигрывание, экспорт), загрузка (picker, очередь, прогресс, retry,
уведомление), коллекции, корзина, настройки.

Нужен эмулятор/устройство с доступным backend (`EXPO_PUBLIC_API_BASE`);
APK собирает `make mobile-maestro`.

### 4.2. Maestro-job'ы в CI

`.github/workflows/mobile-e2e.yml` (`maestro-android`, `maestro-android-tv`,
`maestro-ios`) на раннере не запускались. Локально 22 flow зелёные
(18 телефонных на bot34, 4 TV на tv36).

### 4.3. iOS-края

Keychain переживает `clearState`; PiP и background audio требуют
dev/release-сборки (в Expo Go не работают); security-scoped URL при выборе
файлов из «Файлов»; категория audio session.

### 4.4. TV: реальное железо

Android TV покрыт 4 flow только на эмуляторе `tv36`; поведение реального
пульта не подтверждено (раздельные `MEDIA_PLAY`/`MEDIA_PAUSE` в эмуляторе
доходят, одиночная `MEDIA_PLAY_PAUSE` — нет). Fire TV не проверялся.
Web-TV (`?tv=1`) покрыт Playwright, на реальном ТВ-браузере не открывался.

### 4.5. Загрузка в фоне (mobile, вариант B)

Очередь привязана к экрану: уход отменяет пачку. Нужен Android
foreground-service — отдельная задача.

### 4.6. Проверки, которые локально не запускались

`make semgrep` (нет Semgrep), `make codeql` (идёт в CI),
`make backend-vulncheck` (нужна сеть до proxy.golang.org),
Playwright e2e (нужен свободный :8080), Maestro (нужен эмулятор + APK),
ручной kill -9 рестарт очередей после рефакторинга каркаса (сценарий
покрыт persistence/recovery-тестами `upload_queue_persistence_test.go` и
`extract_test.go`, живой процесс не убивался). Перед релизом закрывает CI.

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
8. Очереди jobs используют общий каркас `services/jobs/queue.go`; новую
   очередь/воркер не писать отдельным циклом lifecycle.
9. Миграции — только через goose (`migrations/run.go`); baseline v17 на
   существующих установках (есть таблица `media`) не выполняется, а
   помечается применённым. Down-миграций нет, откат — из бэкапа.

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
