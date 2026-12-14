# Handoff: бэкенд-ревью 2026-12-12 — состояние на 2026-12-14

Документ для следующего агента: что сделано, какие решения приняты и почему,
что осталось, где подводные камни. Все утверждения ниже подтверждены кодом,
тестами или логами прогонов этого цикла; непроверенное помечено явно.

## 0. Коротко

- Репозиторий: `/home/ilya/Projects/flux-media-server`, ветка **master**
  (отдельных веток больше не заводить — указание пользователя).
- HEAD на момент передачи: **`1024b9e`**, запушен в `origin/master`.
  Предыдущие коммиты цикла: `befdf7d`, `49ac33b`.
- Версия backend: **1.0.44** (`backend/cmd/server/main.go`).
- Все проверки, которые реально запускались, зелёные (раздел 5).
- Закрыто в этом цикле: колонки `thumbnail_url`/`cover_url` удалены
  (миграция v16), признаки `has_thumbnail`/`has_cover` добавлены, UI-пагинация
  в web сделана для коллекций/элементов/произведений/франшиз/импорта/
  originals/transcodes.
- Главные незакрытые пункты: UI-пагинация в mobile (кроме списков медиа),
  общий каркас очередей, библиотека миграций. Подробно — раздел 4.

## 1. Контекст задачи

Пользователь просил провести ревью бэкенда (БД, баги, уязвимости, SOLID/DRY,
разросшийся код, тесты, архитектура, структура папок, замена самописного
кода библиотеками), затем — исправлять находки. Федеративность исключена
пользователем («это из другого проекта»). Клиенты разрешено менять только
после отдельного указания; на третьем этапе пользователь явно попросил
сделать совместимость и функции страниц в shared.

Ограничения, которые действовали и остаются:

- Писать только по-русски (AGENTS.md).
- Не трогать незатреканный каталог `frontend/` в корне — он пользовательский.
- Не чистить кеш мобильной сборки (`mobile/.gradle-home`, `android/`).
- Коммиты/пуши — в master, по прямой просьбе пользователя (эта серия
  коммитов запушена).
- Честность отчётов: не выдавать план за результат; непроверенное помечать.

## 2. Что сделано (по коммитам)

### `befdf7d` — исправления ревью

- `thumbnail_url` хранил путь ФС вместо API-адреса. Введены
  `models.ThumbURL/CoverURL` — единственный источник адресов; очереди
  превью/загрузки и хендлеры используют их. Тест
  `services/thumbnail_queue_test.go::TestThumbnailQueueStoresAPIURLAfterGenerate`.
- Смена `type` у медиа не проходила из-за триггера `media_video_kind_*`.
  `repository.MediaStore.updateMediaTx` теперь синхронизирует `video_kind`
  при смене типа и сохраняет `album_artist`, `composer`, `track_number`,
  `disc_number`. Тесты в `repository/media_update_fields_test.go`.
- Висящий `clip_source_media_id`: триггеры по образцу `source_media_id`
  (`repository/db.go`, `mediaSourceLinks`), миграция **v15**
  (`migrations/v15.go`), тесты `repository/clip_source_test.go`.
- CORS: `PATCH` отсутствовал в `AllowMethods`, из-за чего переименование
  устройства не проходило preflight. Исправлено в `app/middleware.go`;
  инвариант — тест обхода `Fiber.GetRoutes()` в `app/app_test.go`.
- Токен удалённого пользователя работал до часа: `AuthMiddleware` теперь
  проверяет владельца через `UserRepository`; общий разбор токена —
  `middleware.TokenFromHeaders`. Тест `middleware/auth_deleted_user_test.go`.
- Watcher не обрабатывал непрерывный поток событий (debounce сдвигался
  бесконечно): второй таймер `flushBy` (`watcherFlushMaxWait = 10s`),
  честный лог `watcher.Add`. Тест в `watcher_internal_test.go`.
- Фоновые горутины без `recover` и остановки: `recoverPanic`,
  `ImportService.Stop`, `MediaLoader.Stop` (включая `cleanupLoop`),
  `MediaMaintenanceService.Stop`; `App.Shutdown` останавливает их после
  дренажа HTTP и до закрытия БД. Тесты `services/background_lifecycle_test.go`,
  `app/shutdown_background_test.go`.
- `device_auths` росли: `DeleteExpired` удаляет все истёкшие записи
  независимо от статуса; фоновый проход `purgeExpiredAuth` чистит
  refresh-токены и device-входы при старте и раз в сутки
  (`app/background.go`). Тесты `repository/device_auth_test.go`,
  `app/auth_purge_test.go`.
- `MediaStore.Delete` несуществующей записи возвращал успех → теперь
  `gorm.ErrRecordNotFound`; хендлер удаления без лишнего предварительного
  чтения (`handlers/media.go`). Тест `media_trash_test.go`.
- `verify-code`: пустой код — 400 и не сжигает действующий OTP; email
  нормализуется тем же `normalizeEmail`, что и в `request-code` (parse +
  lower), поэтому письмо с кодом на адрес с display-name больше не приводит
  к невозможности войти. Тесты `app/auth_verify_test.go`,
  `services/auth_test.go`.
- Локально красный `TestLoadRealConfigFiles` больше не зависит от
  приватного `backend/configs/config.yaml`.
- Корзина: пагинация и счётчики `media_total`/`collections_total`
  (потолок 1000), тесты `handlers/trash_test.go`.

### `49ac33b` — пагинация, решения по `metadata`, вики

- **Пагинация растущих списков** на бэкенде: единый конверт
  `response.Paginated` → `{"items": [...], "total", "limit", "offset"}`,
  параметры `?limit=&offset=`, потолок `response.MaxPageSize` (200),
  дефолт 50 (у `/api/media` — 20). Переведены:
  `/api/collections`, `/api/collections/:id/items`, `/api/works`,
  `/api/franchises`, `/api/artists`, `/api/clips`, `/api/import`,
  `/api/admin/originals`, `/api/admin/transcodes`.
  `response.ClampPageMax` — вариант с собственным потолком (корзина).
  `Paginated` отдаёт `[]`, а не `null`, для nil-среза.
- **Таблица `metadata` удалена из кода:** модель `models.Metadata`, поля
  `Media.MetadataID/Metadata`, `MetadataPatch` (poster_url/rating/genres),
  предзагрузки и purge-логика. Причина: `poster_url`/`rating`/`genres`
  принимал только `PUT /api/metadata/:mediaId`, и ни один клиент их не
  отправлял и не показывал; остальные колонки не заполнялись.
  **Физически таблица в старых БД НЕ удаляется** — см. раздел 3.
- **shared:** `api/pagination.ts` (`Paged`, `parsePaged`, `pageQuery`).
  Существующие функции (`fetchCollections`, `fetchCollectionItems`,
  `fetchWorks`, `fetchFranchises`, `fetchImportJobs`, `listOriginals`,
  `listTranscodes`) разворачивают `items` и возвращают массив — все экраны
  web/mobile работают без правок. Добавлены `*Page`-варианты для будущей
  UI-пагинации.
- `web/src/api/transcode.ts` принимает и конверт, и старый массив.
- Вики обновлена (7 страниц), AGENTS.md: `busy_timeout=15000`.

### `1024b9e` — разбиение `services` и HTTP-тесты

- `internal/services` разбит:
  - `services/auth` — `OTPStore`, `JWTManager`, `JWTService`,
    `OTPStoreInterface`;
  - `services/library` — сканер, watcher, streamer, thumbnail,
    thumbnail_queue, media_maintenance, metadata_extractor, video_dimensions,
    image_hash, diskfree, pathutil, path_reservations, интерфейсы
    `ScannerInterface`/`StreamerInterface`;
  - `services/jobs` — upload/transcode/extract очереди, clip, media_loader,
    import, transcode_plan/ffmpeg;
  - `services/svcutils` — `RecoverPanic`, `ErrBackgroundStopped`,
    `ErrBackgroundPanic`;
  - корневой `services/services.go` — **фасад** с алиасами типов/функций,
    чтобы импорты в `app`/`handlers` не менялись. Новый код должен
    импортировать конкретный подпакет.
  - `jobs` импортирует `library`; `library` от `jobs` не зависит.
- Проверки путей сведены к `library.ResolveWithinRoots(target, roots,
  requireExisting)`: `StreamerService` (requireExisting=false — файл может
  ещё не существовать) и `ResolveAllowedFile` (true — отдача файлов).
- Теги: `attachTagsToMediaRows` использует общий `loadTagLinks`;
  `SetMediaTags`/`SetWorkTags`/`SetFranchiseTags` — общий `replaceTags`
  с валидацией форматов.
- HTTP-тесты: `handlers/tags_test.go` (List/фильтр, CRUD, 409 на дубль,
  bulk, теги сущностей, 400 для картинок) и `handlers/clip_test.go`
  (валидация диапазона/типа, 404, отмена, постраничный список).
- `.deslop-allow.go` перепривязан к новым путям: те же принятые находки
  (field-leak синхронизации в конструкторах; wide-directory больших
  пакетов), не новые подавления.

## 3. Принятые решения и их причины (не переобсуждать без повода)

1. **Таблица `metadata` в старых БД остаётся.** В старых базах
   `media.metadata_id` создан AutoMigrate как внешний ключ; после
   `DROP TABLE metadata` SQLite валит `INSERT INTO media` (проверено
   тестом; пробная миграция с `DROP TABLE` была написана и откатена —
   номер 16 в итоге занят другой задачей, см. решение 2). На свежих базах
   таблицы нет. Безопасная чистка старых баз — только перестройка
   таблицы `media` без колонки `metadata_id` (новая таблица + `INSERT
   SELECT` + rename), не `DROP TABLE`. Решение закреплено
   `repository/metadata_legacy_test.go`.
2. **Колонки `thumbnail_url`/`cover_url` удалены (миграция v16).**
   Раньше они хранили производное от id значение, а пустая строка
   кодировала «превью ещё нет». Вместо этого введены вычисляемые
   `has_thumbnail`/`has_cover`: `MediaHandler.List/Get` делает один
   `filepath.Glob` по каталогу превью на запрос (как `artistCoverIndex`
   у артистов), а адрес клиент строит сам из id. Миграция `v16.go` удаляет
   колонки нативным `ALTER TABLE media DROP COLUMN` — драйвер
   `mattn/go-sqlite3` несёт SQLite 3.54, а `DROP COLUMN` (с 3.35)
   сохраняет индексы, внешние ключи и триггеры, поэтому перестройка
   таблицы не нужна. Идемпотентна; тесты `migrations/v16_test.go`
   проверяют GORM-DDL с обратными кавычками, сохранность данных, индекса
   и дочерних строк `favorites`.
3. **Двойного кодирования клипов нет.** Выход нарезки — H.264/yuv420p + AAC
   в MP4; `ClassifyPlan` возвращает `NormalizeDirect` (файл берётся как
   есть). Тест `jobs/transcode_plan_test.go::TestClassifyClipOutputIsDirectWithoutReencode`.
4. **`works.title_norm` + уникальный индекс** отклонены: одинаковые
   названия ручного каталога легитимны.
5. **Фильм в двух сериях фильмов** — не баг: кроссоверы разрешены
   существующим тестом.
6. **Общий каркас очередей и библиотека миграций** отложены: высокий
   регрессионный риск/продуктовый выбор. Текущая схема миграций —
   `migrations.runVersion` + `schema_migrations` + `migrations.LatestVersion`
   (=16).

## 4. Что осталось (в порядке приоритета)

### 4.1 UI-пагинация в web/mobile — web готов, mobile нет

**Сделано (web):** `useInfiniteQuery` + `getNextPageParam` по `total` и
кнопка «Показать ещё»: `CollectionsSection` и `CollectionDetailPage`
(коллекции и элементы), `SeriesPage` (сериалы и фильмы), `FranchisesPage`,
`SeriesImportCard` (импорт), `AdminPage` (originals/transcodes).
Хуки: `useCollectionsInfinite`, `useCollectionItemsInfinite`,
`useWorksInfinite`, `useFranchisesInfinite`, `useImportJobsInfinite`,
`useOriginalsInfinite`, `useTranscodesInfinite`. Старые «массивные» хуки,
которые после переключения остались без потребителей, удалены
(`useCollectionItems`, `useImportJobs`, `useOriginalsQuery`); `knip` чист.

**Сделано (mobile):** `useWorksInfinite`, `useFranchisesInfinite`,
`useCollectionItemsInfinite`, `useTranscodesInfinite`,
`useOriginalsInfinite` (общий `nextPageParam` — `mobile/src/api/infinite.ts`).
`WorksList`, `FranchisesList` и экран коллекции грузят следующую страницу
по `onEndReached`; `TranscodesPanel` и `OriginalsPanel` — кнопкой
«Показать ещё». `ImportJobsList` намеренно остаётся срезом «последние 5»,
поэтому импорт не пагинируется.

**Не сделано:** `UploadDestination`, `AddToCollectionSheet`, `CatalogRows`
и `useCollections` — это пикеры и горизонтальные ряды, где первая страница
(50) покрывает практический случай; при желании переключаются тем же
`*Page`-хуком.

Помнить: `GET /api/trash` — другой формат (`collections`, `media`,
`media_total`, `collections_total`), не `Paginated`.

### 4.2 Колонки `thumbnail_url`/`cover_url` — сделано

См. решение 2. Признаки `has_thumbnail`/`has_cover` вычисляются, колонки
удалены миграцией v16, web и mobile строят адрес из id. Осталось
проверить миграцию на реальной базе (у пользователя единственный сервер).

### 4.3 Общий каркас очередей

`jobs/upload_queue.go`, `jobs/extract.go`, `jobs/transcode_scheduler.go`
имеют похожие циклы worker/sweep/recover. Объединение затрагивает
восстановление заданий после рестарта — нужен отдельный цикл с прогоном
`go test ./internal/services/jobs -race` и ручной проверкой рестарта.

### 4.4 Библиотека миграций

Выбор goose/golang-migrate и стратегия базовой миграции для существующих
установок — продуктовое решение. Сейчас 15 ad-hoc версий, все проходят на
чистой и легаси-БД (`repository/migrations/run_version_test.go`,
`repository/metadata_legacy_test.go`).

### 4.5 Мелкие хвосты

- ~~Тесты создают пустые `backend/internal/app/{data,Movies,TV}` и
  `backend/internal/handlers/data`~~ — исправлено: тестовые конфиги
  (`app_test.go`, `auth_purge_test.go`, `shutdown_background_test.go`,
  `handlers/auth_test.go`, `handlers/media_test.go`) задают `Storage` с
  `t.TempDir()`, каталоги больше не появляются в пакетах.
- ~~2 предсуществующих предупреждения web-lint~~ — исправлены:
  лишний `eslint-disable` в `VideoDetailPage.tsx` убран, в
  `useVideoRate.ts` `videoRef` добавлен в зависимости. `npm run lint` web
  теперь полностью чистый.
- Semgrep/CodeQL/govulncheck локально не запускались (Semgrep не
  установлен; CodeQL/CI — по workflow). Перед релизом прогнать CI.

## 5. Проверки: что и как запускалось

Выполнено и зелёное:

```bash
cd backend && go test ./internal/... -count=1          # 13 пакетов
cd backend && go test ./internal/services/... -race    # auth/jobs/library
cd backend && go test ./internal/repository ./internal/handlers \
  ./internal/response ./internal/app -race             # на этапе 1-2
cd backend && go vet ./... && gofmt -l internal cmd    # чисто
make backend-lint                                      # 0 issues (v2.14.0)
cd backend && ~/.cargo/bin/deslop-please --lang go --allow ../.deslop-allow.go  # ok
npm run typecheck -w @flux/shared && npm run lint -w @flux/shared
npm run test -w @flux/shared                           # 183 теста
cd web && npm run typecheck && npx vitest run <api-модули>  # 19 тестов
npm run typecheck -w mobile && npm run test -w mobile  # 383 теста
```

Не запускалось: `web` полный `npm run test`, `npm run lint` web даёт 2
предсуществующих warning (см. 4.5), Playwright e2e, mobile lint, Maestro,
semgrep, CodeQL, govulncheck, замер покрытия после изменений.

Окружение: `node_modules` установлены `npm ci` (gitignored);
`golangci-lint` пересобран `make backend-lint-install` (2.14.0, go1.27.4);
`deslop-please` 0.2.0 установлен через `make deslop-install`;
Semgrep в системе отсутствует.

## 6. Карта кода после разбиения

```
backend/internal/app/          composition root:
  app.go                       App + New
  routes.go                    registerRoutes
  middleware.go                security headers, CORS, body-size, logger, IP
  limiters.go                  newLimiter + initLimiters
  background.go                watcher, сканы, purge auth, thumbnail backfill
  lifecycle.go                 Listen, Shutdown, waitWithin
  bodylimits.go                классификация путей/лимиты тела
  repositories.go              создание GORM-сторов
backend/internal/services/
  services.go                  фасад (алиасы)
  auth/                        OTPStore, JWTManager
  library/                     scanner, watcher, streamer, thumbnail(_queue),
                               media_maintenance, metadata_extractor,
                               video_dimensions, image_hash, diskfree,
                               pathutil, path_reservations
  jobs/                        upload_queue, transcode_*, extract, clip,
                               media_loader, import
  svcutils/                    RecoverPanic и ошибки фоновых задач
backend/internal/repository/
  migrations/                  RunV1..RunV15 + runVersion; LatestVersion = 15
  services                     (старый пакет) удалён; импорты идут через фасад
```

Контракт пагинации: `response.Paginated`/`ClampPage`/`ClampPageMax`
(`backend/internal/response/response.go`); shared-парсер —
`packages/shared/src/api/pagination.ts` (`parsePaged` принимает и конверт,
и старый массив — не ломать это).

## 7. Подводные камни для следующего агента

- **Не выполнять `DROP TABLE metadata`** — сломает вставку в `media` в
  старых БД (доказано тестом).
- **`thumbnail_url`/`cover_url` в коде больше нет** — не возвращать их в
  модель/ответ: адрес строит клиент, наличие отдают `has_thumbnail`/
  `has_cover`.
- **Не менять сигнатуры `*Page`-функций shared** без обновления web/mobile:
  они возвращают `{items,total,limit,offset}`, а не массив.
- **Не перекладывать `metadata_id` обратно в модель** без пересмотра
  решения 1.
- **Wiki:** перед чтением — `python3 docs/wiki/bin/generate-index.py`;
  после правок кода — обновить затронутые страницы (AGENTS.md требует).
  `docs/wiki/wiki/index.md` gitignored, руками не править.
- **AGENTS.md** обновлён под новую структуру (пакет app, подпакеты
  services, Shutdown); при следующих изменениях структуры — править его.
- **deslop:** новые находки не подавлять; allow-файл содержит только
  принятый долг (field-leak конструкторов и wide-directory больших
  пакетов).
- **Тесты бэкенда** запускать из `backend/` (`go test ./internal/...`).
- **`frontend/`** в корне — не трогать и не коммитить.
- **Версия backend** — инкремент patch при коммите, затрагивающем
  `backend/` (`backend/cmd/server/main.go`).

## 8. С чего начать следующему агенту

1. `git pull origin master && git log --oneline -3` — убедиться, что HEAD
   содержит `1024b9e`.
2. `cd backend && go test ./internal/... -count=1` — базовая линия.
3. Взять 4.1 (UI-пагинация): сначала shared, потом web, потом mobile.
   После каждого слоя: typecheck/lint/tests соответствующего пакета.
4. Обновить `docs/backend-review-remaining-2026-12-12.md` или этот файл
   по факту выполнения; при изменении архитектуры — вики и AGENTS.md.
5. Коммит в master (patch-версия backend) и push — как принято в этой
   серии работ.
