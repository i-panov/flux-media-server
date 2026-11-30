---
title: mod-backend — Go API, очереди и хранилище
category: Modules
summary: Go-сервис на Fiber + GORM + SQLite: composition root, слои handlers/services/repository, очереди upload/transcode/extract, сканер и настройки инстанса
tags: [module, backend, go, fiber, gorm, sqlite]
sources: [src-agents, src-readme]
created: 2026-11-30
updated: 2026-11-30
---

# mod-backend — Go API, очереди и хранилище

## Description

Backend — слой, владеющий данными и отдающий API обоим клиентам. Стек: Go 1.27, Fiber, GORM, SQLite через CGO-драйвер `mattn/go-sqlite3`.[^1] Модуль называется `flux`, а не `flux-media-server` — это важно для импортов внутри репозитория.[^2]

Точка сборки — `backend/internal/app/app.go`: там DI, регистрация маршрутов и lifecycle.[^3] Слои разделены по ответственности: `handlers/` принимает `*fiber.Ctx` и формирует ответы через `response.Error()`/`response.OK()`, `services/` держит бизнес-логику, `repository/` — доступ к данным; интерфейсы обоих слоёв вынесены в отдельные `interfaces.go`.[^4] Модели — GORM-структуры в `models/`, миграции — ad-hoc в `repository/db.go` с версией в таблице `schema_migrations`.[^5]

Фоновая работа вынесена в очереди upload/transcode/extract. Они стартуют не сразу, а после создания каталогов и валидации `contentDirs`; при остановке `Shutdown` дожидается завершения скана и backfill dimensions.[^6] Настройки инстанса хранятся в key/value-таблице `settings`: persisted-значение вроде `storage.auto_cleanup_originals` перекрывает YAML, а конфиг остаётся fallback'ом.[^7]

## Границы и инварианты

- **Никакой бизнес-логики в хендлерах** — только разбор запроса и вызов сервиса; ошибки репозитория мапятся через `repoError`.[^8]
- **Контекст запроса** — репозитории получают `c.UserContext()`, а не собственный `context.Background()`.[^8]
- **Каталоги и медиа** — данные в `/app/data`, медиа лежит в каталоге библиотеки, смонтированном rw; конфиг монтируется ro.[^9]
- **Память** — HTTP-движок буферизует тело загрузки в RAM, поэтому `server.max_upload_size` (2 ГБ в примере) напрямую влияет на потребление памяти.[^10]
- **Секреты и OTP** — `auth.jwt_secret` не короче 32 символов; связка `debug + allow_unknown_email` возвращает OTP в ответе вместо отправки по SMTP.[^11]

## Appearances in Sources

- [[src-agents](pages/src-agents.md)] — слои, очереди, миграции, настройки, паттерны
- [[src-readme](pages/src-readme.md)] — требования, запуск, Docker, конфигурация, память при загрузке

## Related Concepts

- [[dec-sqlite-cgo](pages/dec-sqlite-cgo.md)] — выбор SQLite через CGO и его последствия (WAL, миграции)
- [[mod-shared](pages/mod-shared.md)] — общие контракты, которыми backend отвечает клиентам
- [[mod-web](pages/mod-web.md)] — потребитель API через same-origin `/api`
- [[mod-mobile](pages/mod-mobile.md)] — потребитель API через Bearer-транспорт

[^1]: [[src-agents](pages/src-agents.md)] §вступление L5-6 — "Go backend (Fiber + GORM + SQLite)"
[^2]: [[src-agents](pages/src-agents.md)] §«Backend» L41 — "Module: `flux`, не `flux-media-server`"
[^3]: [[src-agents](pages/src-agents.md)] §«Архитектура» L143 — "`app/app.go` — DI, маршруты, lifecycle (composition root)"
[^4]: [[src-agents](pages/src-agents.md)] §«Архитектура» L145-148 [synthesis] — роли handlers/, services/, repository/ и расположение интерфейсов
[^5]: [[src-agents](pages/src-agents.md)] §«Архитектура» L147-148 — "ad-hoc миграции в `db.go` с версией в `schema_migrations`"
[^6]: [[src-agents](pages/src-agents.md)] §«Архитектура» L159-160 — "Очереди upload/transcode/extract стартуют после создания каталогов и валидации `contentDirs`; `Shutdown` ждёт скан и backfill dimensions."
[^7]: [[src-agents](pages/src-agents.md)] §«Архитектура» L150-153 — "persisted-значение (`storage.auto_cleanup_originals`) перекрывает YAML, конфиг остаётся fallback'ом"
[^8]: [[src-agents](pages/src-agents.md)] §«Ключевые паттерны» L205-207 — "Backend-хендлеры принимают `*fiber.Ctx`, репозитории — `c.UserContext()`", "ошибки репозитория мапятся `repoError`"
[^9]: [[src-agents](pages/src-agents.md)] §«Конфиг и Docker» L241 — "Данные: `/app/data`; медиа — каталог библиотеки (rw), конфиг монтируется ro."
[^10]: [[src-readme](pages/src-readme.md)] §«Память при загрузке» L145-147 — "HTTP-движок буферизует тело загрузки в RAM"
[^11]: [[src-readme](pages/src-readme.md)] §«Конфигурация» L153-154 — "`auth.jwt_secret` — не короче 32 символов", "`auth.allow_unknown_email: true` + `debug: true` — OTP без SMTP"
