---
title: dec-sqlite-cgo — SQLite через CGO-драйвер
category: Decisions
summary: Выбор SQLite (mattn/go-sqlite3) с CGO, WAL, busy_timeout=15000 и _txlock=immediate; миграции на goose (SQL через embed, baseline v17) с прежней таблицей schema_migrations
tags: [decision, reconstructed, sqlite, cgo, storage, migrations]
sources: [src-agents, src-readme]
created: 2026-11-30
updated: 2026-12-14
---

# dec-sqlite-cgo — SQLite через CGO-драйвер

**Тип:** reconstructed. Формального ADR нет; решение видно из требований, конфигурации и структуры миграций в [[src-agents](pages/src-agents.md)] и [[src-readme](pages/src-readme.md)].

## Решение

Хранилище — SQLite через `mattn/go-sqlite3`, поэтому сборка требует CGO.[^1] Режим работы задан тремя параметрами: WAL, `busy_timeout=15000` и `_txlock=immediate` (значение в коде; в AGENTS.md остался устаревший `5000`).[^2] Схема поддерживается миграциями на `github.com/pressly/goose/v3` в пакете `repository/migrations/` (Verified 2026-12-14 по `migrations/run.go`): без CLI, SQL-baseline v17 через `embed` создаёт текущую схему с нуля, Go-версии `v01`…`v16` сохранены с номерами и идемпотентностью (нужны Go-логика и проверки колонок), существующие установки с таблицей `media` получают v17 как применённую без выполнения его SQL. Таблица `schema_migrations` прежнего формата (`version`, `applied_at`) сохранена кастомным `goose.Store`, актуальный номер — `migrations.LatestVersion = 17`. В `db.go` остались bootstrap, `AutoMigrate`, триггеры и сиды. Go-модуль называется `flux` — короткое имя упрощает импорты внутри репозитория.[^4]

## Почему так

Self-hosted сервер, который разворачивается одной командой `docker compose up -d`, выигрывает от нулевой внешней зависимости: нет отдельного сервера БД, нет сети до него, нет отдельного тома под данные СУБД — данные лежат в `/app/data`.[^5] CGO-драйвер выбран как самый зрелый путь к SQLite в Go, ценой обязательного CGO в сборке и усложнения кросс-компиляции.

Настройки WAL и `_txlock=immediate` — это ответ на конкурентный доступ: WAL разрешает параллельное чтение при записи, `busy_timeout=15000` сглаживает короткие блокировки, а `immediate` берёт блокировку записи в начале транзакции, что снижает вероятность `SQLITE_BUSY` в середине работы.[^2]

## Последствия

- **Плюс:** сборка в один бинарник `flux-server` и один каталог данных; Docker-образ включает ffmpeg и собранный web.[^6]
- **Плюс:** тесты не требуют внешней БД — `go test ./internal/...` работает на in-memory SQLite, и ffmpeg для них не обязателен.[^7]
- **Минус:** CGO обязателен и для сборки, и для тестового окружения; без тулчейна сборка не воспроизводится.[^1]
- **Минус:** SQL-baseline и будущие миграции декларативны, но `v01`…`v16` остаются Go-кодом (требуют проверок схемы/Unicode/ФС); down-миграций нет, контроль версии — в `schema_migrations`.
- **Минус:** SQLite — это один писатель; горизонтальное масштабирование записи вне модели.

## Открытые вопросы

- **Ответ (2026-12-14, по коду):** down-миграций нет. Go-версии выполняются goose через `RunTx` (gorm-обёртка поверх того же `*sql.Tx`), SQL-baseline — в транзакции goose; запись в `schema_migrations` пишется в той же транзакции, поэтому обрыв внутри версии откатывается целиком, а обрыв между версиями безопасен. Откат назад возможен только восстановлением БД из бэкапа — rollback-пути в коде нет.
- Есть ли регламент на «тяжёлые» миграции при большой библиотеке (перестройка таблиц) — тоже не описано.
- **Ответ (2026-12-14, по коду):** прецедент появился — `migrations/v16.go` удаляет колонки `media.thumbnail_url`/`media.cover_url` нативным `ALTER TABLE media DROP COLUMN`. Перестройка таблицы не нужна: драйвер `mattn/go-sqlite3` несёт SQLite 3.54 (проверено `select sqlite_version()`), а `DROP COLUMN` есть с 3.35 и сохраняет индексы, внешние ключи и триггеры. Миграция идемпотентна (отсутствующие колонки пропускаются), тесты — `migrations/v16_test.go`: реальный GORM-DDL с обратными кавычками, сохранность данных, постороннего индекса и дочерних строк `favorites`.

## Appearances in Sources

- [[src-agents](pages/src-agents.md)] — требования к CGO, параметры SQLite, миграции, Docker
- [[src-readme](pages/src-readme.md)] — требования к окружению, данные в `/app/data`

## Related Concepts

- [[mod-backend](pages/mod-backend.md)] — слой repository и composition root
- [[dec-shared-first](pages/dec-shared-first.md)] — второе структурное решение репозитория
- [[dec-web-no-offline](pages/dec-web-no-offline.md)] — решение о границах клиентов

[^1]: [[src-readme](pages/src-readme.md)] §«Требования» L27 — "Go **1.27** и CGO (SQLite `mattn/go-sqlite3`)" и [[src-agents](pages/src-agents.md)] §«Backend» L42 — "CGO обязателен для `mattn/go-sqlite3`"
[^2]: [[src-agents](pages/src-agents.md)] §«Backend» L43 — "SQLite WAL, `busy_timeout=5000`, `_txlock=immediate`"
[^3]: [[src-agents](pages/src-agents.md)] §«Архитектура» L147-148 — "ad-hoc миграции в `db.go` с версией в `schema_migrations`"
[^4]: [[src-agents](pages/src-agents.md)] §«Backend» L41 — "Module: `flux`, не `flux-media-server`"
[^5]: [[src-agents](pages/src-agents.md)] §«Конфиг и Docker» L241 — "Данные: `/app/data`; медиа — каталог библиотеки (rw), конфиг монтируется ro"
[^6]: [[src-agents](pages/src-agents.md)] §«Backend» L38 — "CGO_ENABLED=1 go build -o flux-server ./cmd/server"; §«Конфиг и Docker» L242-243 — "Образ включает ffmpeg/ca-certificates и собранный web (`/app/web`, включается `web_dist`)"
[^7]: [[src-agents](pages/src-agents.md)] §«Backend» L37 — "go test ./internal/... -count=1       # in-memory SQLite, ffmpeg не обязателен"
