---
title: mod-backend — Go API, очереди и хранилище
category: Modules
summary: Go-сервис на Fiber + GORM + SQLite: composition root, слои handlers/services/repository, очереди upload/transcode/extract на общем каркасе, goose-миграции, сканер и настройки инстанса
tags: [module, backend, go, fiber, gorm, sqlite]
sources: [src-agents, src-readme, src-fixes-2026-11-25, src-device-code-auth]
created: 2026-11-30
updated: 2026-12-27
---

# mod-backend — Go API, очереди и хранилище

## Description

Backend — слой, владеющий данными и отдающий API обоим клиентам. Стек: Go 1.27, Fiber, GORM, SQLite через CGO-драйвер `mattn/go-sqlite3`.[^1] Модуль называется `flux`, а не `flux-media-server` — это важно для импортов внутри репозитория.[^2]

Точка сборки — пакет `backend/internal/app`: `app.go` (DI и `New`), `routes.go` (маршруты), `middleware.go` (цепочка middleware), `limiters.go` (бюджеты), `background.go` (watcher, сканы, чистка токенов), `lifecycle.go` (`Listen`, `Shutdown`).[^3] Слои разделены по ответственности: `handlers/` принимает `*fiber.Ctx` и формирует ответы через `response.Error()`/`response.OK()`, `repository/` — доступ к данным; интерфейсы обоих слоёв вынесены в отдельные `interfaces.go`.[^4] Пакет `services/` разбит на подпакеты (2026-12-12): `services/auth` (OTP и JWT), `services/library` (сканер, watcher, streamer, превью, метаданные файлов, проверки путей и диска), `services/jobs` (очереди upload/transcode/extract на общем каркасе `queue.go`, нарезка клипов, media-loader, импорт) и `services/svcutils` (общий recover фоновых задач). Корневой `services` — фасад с алиасами для существующих импортов; новый код импортирует конкретный подпакет. Модели — GORM-структуры в `models/`. Миграции — на `github.com/pressly/goose/v3` в пакете `repository/migrations/` (Verified 2026-12-14 по `migrations/run.go`): Go-версии `v01`…`v16` сохранены с номерами и идемпотентностью, SQL-baseline v17 через `embed` создаёт текущую схему с нуля, существующие установки (есть таблица `media`) получают v17 как применённую без выполнения SQL. Формат таблицы `schema_migrations` (`version`, `applied_at`) сохранён кастомным `goose.Store`, актуальная версия — `migrations.LatestVersion = 18`; `db.go` — bootstrap, `AutoMigrate` (только тесты), `FinalizeSchema` (индексы/сиды/триггеры в production), триггеры и сиды. С 2026-12-27 production не запускает GORM AutoMigrate: перед миграциями снимается автобэкап SQLite (`VACUUM INTO`, 3 копии), схему ведут goose-миграции; существующие БД получают версии новее v17 (источник: docs/review-2026-12-26.md, backend/internal/app/app.go, repository/backup.go, migrations/run.go).[^5]

Фоновая работа вынесена в очереди upload/transcode/extract. Они стартуют не сразу, а после создания каталогов и валидации `contentDirs`; при остановке `Shutdown` дожидается скана, backfill dimensions, импорта, media-loader, проходов обслуживания и чистки auth-токенов.[^6] Настройки инстанса хранятся в key/value-таблице `settings`: persisted-значение вроде `storage.auto_cleanup_originals` перекрывает YAML, а конфиг остаётся fallback'ом.[^7]

## Границы и инварианты

- **Никакой бизнес-логики в хендлерах** — только разбор запроса и вызов сервиса; ошибки репозитория мапятся через `repoError`.[^8]
- **Контекст запроса** — репозитории получают `c.UserContext()`, а не собственный `context.Background()`.[^8]
- **Каталоги и медиа** — данные в `/app/data`, медиа лежит в каталоге библиотеки, смонтированном rw; конфиг монтируется ro.[^9]
- **Память** — HTTP-движок буферизует тело загрузки в RAM, поэтому `server.max_upload_size` (2 ГБ в примере) напрямую влияет на потребление памяти.[^10]
- **Секреты и OTP** — `auth.jwt_secret` не короче 32 символов; связка `debug + allow_unknown_email` возвращает OTP в ответе вместо отправки по SMTP.[^11]

## Устойчивость и целостность

- **Порядок остановки уточнён:** скан/watcher отменяются до дренажа HTTP, а очереди останавливаются последними — иначе воркер может писать в уже закрытую БД; при этом `Shutdown` по-прежнему дожидается backfill dimensions.[^12][^6]
- **Переименование файла не теряет медиа:** при дедупе по хэшу живая и auto-trashed строка различаются, запись переносится на новый путь с сохранением избранного, прогресса и коллекций; watcher обрабатывает Remove/Rename раньше Create.[^13]
- **Sweep не хоронит живое медиа:** перед `TrashMissing` проверяются publishing-пути и `os.Stat`, ошибки доступа пропажей не считаются.[^14]
- **Пути к контенту абсолютные,** относительные строки переписаны миграцией v14 — см. [[dec-content-path-v14](pages/dec-content-path-v14.md)].[^15]
- **Мутации под лимитером:** write-лимитер по пользователю с отдельными бюджетами у upload/extract/cover/clip — см. [[dec-write-limiter](pages/dec-write-limiter.md)].[^16]
- **Статические проверки:** golangci-lint (bug/security), `govulncheck` с пином `toolchain go1.27.4`, CodeQL extended, локальный Semgrep и `deslop` — см. [[dec-static-analysis](pages/dec-static-analysis.md)].
- **Инвариант авторизации проверяется тестом:** обход всех зарегистрированных `/api`-роутов требует 401 без токена, кроме health и публичного auth.[^17]
- **Признак наличия превью/обложки вычисляется, а не хранится:** колонки `media.thumbnail_url`/`cover_url` удалены миграцией v16; адрес превью — производное от id (`/api/media/<id>/thumb|cover`), а `has_thumbnail`/`has_cover` в JSON заполняет `MediaHandler` одним `filepath.Glob` по каталогу превью на запрос (как `artistCoverIndex` у артистов). Клиенты проверяют флаги и строят URL сами — см. [[dec-sqlite-cgo](pages/dec-sqlite-cgo.md)].
- **Фоновые задачи защищены от паники и остановки:** `services.recoverPanic` переводит задачу в ошибку (процесс живёт), у `ImportService`, `MediaLoader`, `ClipService` и `MediaMaintenanceService` есть `Stop()`; `Shutdown` останавливает их до закрытия БД, чтобы горутина не писала в уже закрытую базу.
- **Signed stream URL привязан к сессии:** `POST /api/media/stream-sign` подписывает `uid|sid|media|exp` (sid = device_id сессии из access-токена), публичный `GET /api/stream/:id` проверяет HMAC, срок, существование пользователя и живую сессию устройства (`HasActiveDeviceSession`); logout/revoke устройства закрывают выданные ссылки сразу. Токены старого формата без `sid` остаются привязаны к uid. Media-loader публикует файл без перезаписи (`os.Link`/O_EXCL-копия), резервирует путь до появления файла, нормализует `Content-Type` для выбора расширения и обновляет `job.mediaType` при аудио-override, чтобы `Cancel` отменял нужную очередь (Verified 2026-12-18 по `handlers/media.go`, `services/auth/stream_token.go`, `services/jobs/media_loader.go`).
- **Очереди jobs используют общий каркас:** `services/jobs/queue.go` задаёт контракт `Claim → Execute → Finish`, `RequeueStale` (processing → queued при старте) и `Stop` (отмена контекста + ожидание; fail при остановке возвращает задание в queued, а не пишет terminal error), а также общий worker-loop, recover паники и sweep терминальных; доменные статусы и обработка передаются хуками (Verified 2026-12-14 по `queue.go`, `extract.go`, `upload_queue.go`, `transcode_scheduler.go`).

## Авторизация и устройства

Вход по коду добавляет в backend два публичных маршрута и пять под access-токеном (текущий пользователь, выход, список устройств, отзыв, переименование), плюс два маршрута подтверждения (`inspect`/`approve`) со своим лимитером; поверхность и лимитеры — [[api-auth-device](pages/api-auth-device.md)], поток — [[flow-device-code-auth](pages/flow-device-code-auth.md)]. Два решения из этой области стоит держать в голове при правках: в базе лежат только HMAC-SHA256-хэши кодов с серверным pepper, а в JWT добавлен `jti`, иначе два входа одного пользователя в одну секунду давали одинаковый refresh-токен.[^18]

## Appearances in Sources

- [[src-agents](pages/src-agents.md)] — слои, очереди, миграции, настройки, паттерны
- [[src-readme](pages/src-readme.md)] — требования, запуск, Docker, конфигурация, память при загрузке
- [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] — целостность библиотеки, shutdown, DoS-лимиты

## Ревью 2026-12-26 (исправлено 2026-12-27)

Источник: `docs/review-2026-12-26.md`, `docs/STATE.md` §2.1.

- Аудиоклипы публикуются в `audio_path` (не в карантин), `OriginalDelete` защищает файл с записью Media.
- Периодический скан пропускает файлы с прежними size+mtime (`media.file_mtime`), дефолтный интервал 900 с, новый каталог сканируется watcher'ом.
- SendFile экранирует путь (`EscapedPath`) во всех точках; upload — потоковый multipart с проверкой `media_type` по расширению.
- AuthMiddleware проверяет живой `sid` (TTL-кэш 10 с), Refresh различает 401/500 и идемпотентно ротирует токен в окне перекрытия; OTP-lockout снимается перевыпуском, pepper выводится из jwt_secret.
- ffmpeg ограничен `-protocol_whitelist file`, ошибки Direct не ретраятся, краш после Create распознаётся как свой media_id; lyrics/теги/коллекции/сортировки закрыты по P3.
- Второй проход: `/works/:id/items` с пагинацией, batched-загрузка сезонов и скрытие медиа в корзине; валидация каталога; RunV*/runVersion удалены; `OriginalsStatus` без N+1; очереди различают 404/500; health отдаёт `max_upload_size`; publish-резерв upload держится до Media; request-code шлёт SMTP асинхронно.

## Related Concepts

- [[dec-sqlite-cgo](pages/dec-sqlite-cgo.md)] — выбор SQLite через CGO и его последствия (WAL, миграции)
- [[mod-shared](pages/mod-shared.md)] — общие контракты, которыми backend отвечает клиентам
- [[mod-web](pages/mod-web.md)] — потребитель API через same-origin `/api`
- [[mod-mobile](pages/mod-mobile.md)] — потребитель API через Bearer-транспорт
- [[dec-content-path-v14](pages/dec-content-path-v14.md)] — абсолютные пути и миграция v14
- [[dec-write-limiter](pages/dec-write-limiter.md)] — лимитер мутаций и бюджеты маршрутов
- [[dec-session-epoch](pages/dec-session-epoch.md)] — поколение сессии на стыке shared и сервера
- [[api-surface](pages/api-surface.md)] — маршруты, middleware и лимитеры в `app.go`
- [[flow-upload-to-library](pages/flow-upload-to-library.md)] — путь файла от загрузки до записи

[^1]: [[src-agents](pages/src-agents.md)] §вступление L5-6 — "Go backend (Fiber + GORM + SQLite)"
[^2]: [[src-agents](pages/src-agents.md)] §«Backend» L41 — "Module: `flux`, не `flux-media-server`"
[^3]: [[src-agents](pages/src-agents.md)] §«Архитектура» L143 — "`app/app.go` — DI, маршруты, lifecycle (composition root)"
[^4]: [[src-agents](pages/src-agents.md)] §«Архитектура» L145-148 [synthesis] — роли handlers/, services/, repository/ и расположение интерфейсов
[^5]: [[src-agents](pages/src-agents.md)] §«Архитектура» L147-148 — "ad-hoc миграции в `db.go` с версией в `schema_migrations`"; исторически так и было, переход на goose и baseline v17 — `backend/internal/repository/migrations/run.go` (Verified 2026-12-14).
[^6]: [[src-agents](pages/src-agents.md)] §«Архитектура» L159-160 — "Очереди upload/transcode/extract стартуют после создания каталогов и валидации `contentDirs`; `Shutdown` ждёт скан и backfill dimensions."
[^7]: [[src-agents](pages/src-agents.md)] §«Архитектура» L150-153 — "persisted-значение (`storage.auto_cleanup_originals`) перекрывает YAML, конфиг остаётся fallback'ом"
[^8]: [[src-agents](pages/src-agents.md)] §«Ключевые паттерны» L205-207 — "Backend-хендлеры принимают `*fiber.Ctx`, репозитории — `c.UserContext()`", "ошибки репозитория мапятся `repoError`"
[^9]: [[src-agents](pages/src-agents.md)] §«Конфиг и Docker» L241 — "Данные: `/app/data`; медиа — каталог библиотеки (rw), конфиг монтируется ro."
[^10]: [[src-readme](pages/src-readme.md)] §«Память при загрузке» L145-147 — "HTTP-движок буферизует тело загрузки в RAM"
[^11]: [[src-readme](pages/src-readme.md)] §«Конфигурация» L153-154 — "`auth.jwt_secret` — не короче 32 символов", "`auth.allow_unknown_email: true` + `debug: true` — OTP без SMTP"
[^12]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«DoS и устойчивость» L59-60 — "Shutdown сначала отменяет скан/watcher, затем дренирует HTTP и только потом останавливает очереди."
[^13]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Целостность библиотеки и данных» L11-16 — "`createNewMedia` при дедупе по хэшу различает живую и auto-trashed строку... сохраняя избранное, прогресс и коллекции"
[^14]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Целостность библиотеки и данных» L17-19 — "перед `TrashMissing` проверяются зарезервированные publishing-пути и фактическое наличие файла (`os.Stat`); ошибки доступа не считаются пропажей"
[^15]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Целостность библиотеки и данных» L20-24 — "существующие относительные... переписываются миграцией v14"
[^16]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«DoS и устойчивость» L49-51 — "Мутации закрыты write-лимитером по пользователю"
[^17]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Второй проход» L125-126 — "тест обходит все зарегистрированные `/api`-роуты и требует 401 без токена"
[^18]: Хэши — HMAC-SHA256 с серверным pepper (дефолт `jwt_secret`, опция `device_pepper`); изначально голый SHA-256 — [[src-device-code-auth](pages/src-device-code-auth.md)] §«Безопасность» L31-32. Про `jti` в JWT — там же, L44-45.
