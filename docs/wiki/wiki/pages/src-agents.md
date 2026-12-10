---
title: AGENTS.md — структура, команды и конвенции
category: Sources
summary: Правила разработки: структура репозитория, команды по пакетам, слои архитектуры, ключевые паттерны, версионирование и проверки перед коммитом
tags: [source, agents, conventions, architecture]
sources: [src-agents]
created: 2026-11-30
updated: 2026-12-10
---

# AGENTS.md — структура, команды и конвенции

**Source:** `raw/AGENTS.md` — снимок корневого `AGENTS.md` из рабочего дерева на 2026-11-30. Относительно коммита `47735e1` в нём две незакоммиченные правки: `Go 1.25` исправлен на `Go 1.27` и добавлена строка про CI workflow `.github/workflows/security.yml`. Глобальный `~/.gitignore` игнорирует любые `AGENTS.md`, поэтому корневой `.gitignore` проекта содержит negation `!AGENTS.md` — без неё снимок не попал бы в коммит.
**Date ingested:** 2026-11-30
**Type:** document (agent instructions / engineering conventions)

## Summary

AGENTS.md — самый плотный структурный документ репозитория: он описывает стек (Go backend на Fiber + GORM + SQLite, React web, Expo mobile, общий код в `packages/shared`),[^1] дерево каталогов, команды по каждому пакету, слои архитектуры и правила, которым обязан следовать любой контрибьютор — человек или агент.

Документ фиксирует не только «что где лежит», но и ограничения-инварианты: backend-модуль называется `flux`, CGO обязателен, SQLite работает в WAL с `busy_timeout=5000` и `_txlock=immediate`;[^2] shared — чистый TS без JSX, DOM, React Native и localStorage с тремя рантайм-зависимостями;[^3] web-API same-origin, а offline в web не поддерживается осознанно.[^4] Отдельный раздел «Честность отчётов» запрещает выдавать план за сделанную работу — этот принцип я применяю и к самой вики.

Ещё документ задаёт процесс: проверки перед коммитом для всех четырёх пакетов, статический анализ через `make`, схему версионирования по пакетам и обязательное правило писать только по-русски.[^5]

## Key Takeaways

- **Composition root — `app/app.go`:** DI, маршруты и lifecycle собраны в одном месте.[^6]
- **Слои backend:** `handlers → services → repository`; интерфейсы вынесены в `services/interfaces.go` и `repository/interfaces.go`, ad-hoc миграции — в `db.go` с версией в `schema_migrations`.[^7]
- **Очереди и shutdown:** очереди upload/transcode/extract стартуют после создания каталогов и валидации `contentDirs`, `Shutdown` ждёт скан и backfill dimensions.[^8]
- **Настройки перекрывают YAML:** persisted-значение `storage.auto_cleanup_originals` в таблице `settings` перекрывает конфиг, YAML остаётся fallback'ом.[^9]
- **Web:** `src/routeTree.gen.ts` генерируется `tsr` и коммитится; PWA service worker обязан сохранять литерал `self.__WB_MANIFEST`.[^10]
- **Shared — единственный источник API/очереди/lyrics-логики;** mobile не дублирует fetch-контракты, web-модули `src/core/*` — тонкие реэкспорты.[^11]
- **Mobile:** сессия только в SecureStore, `AuthGate` защищает табы, публичная настройка сервера — `/server`.[^12]
- **Версионирование по пакетам:** backend `1.0.x` в `cmd/server/main.go`, web и mobile — patch в `package.json`, mobile дополнительно синхронизирует `app.json` и `version-code`.[^13]
- **Текущий релиз mobile — 0.1.53** (совпадает с `mobile/package.json`).[^14]
- **Работа с вики объявлена обязательной:** перед задачей читать оглавление вики, после правок кода обновлять затронутые страницы через `wiki-update`, новые модули заводить через `wiki-ingest` (раздел добавлен в документ после снятия снимка — см. «Дрейф после снимка»).

## Entities & Concepts

- [[mod-backend](pages/mod-backend.md)] — слои, очереди, миграции, настройки
- [[mod-web](pages/mod-web.md)] — features/api/routes/core, PWA, same-origin
- [[mod-mobile](pages/mod-mobile.md)] — expo-router, SecureStore, AuthGate, downloads
- [[mod-shared](pages/mod-shared.md)] — контракты, transport, KeyValueStore
- [[dec-shared-first](pages/dec-shared-first.md)] — почему контракты живут в shared
- [[dec-sqlite-cgo](pages/dec-sqlite-cgo.md)] — CGO, WAL, ad-hoc миграции
- [[dec-web-no-offline](pages/dec-web-no-offline.md)] — осознанный отказ от offline в web

## Relation to Other Wiki Pages

Документ дополняет [[src-readme](pages/src-readme.md)]: README отвечает «как запустить», AGENTS — «как устроено и почему». Ни один из них не является формальным ADR: решения в AGENTS зафиксированы как правила, но без даты принятия и без альтернатив — поэтому страницы [[dec-shared-first](pages/dec-shared-first.md)], [[dec-sqlite-cgo](pages/dec-sqlite-cgo.md)] и [[dec-web-no-offline](pages/dec-web-no-offline.md)] помечены как reconstructed, а не sourced.

## Дрейф после снимка

После снятия снимка `raw/AGENTS.md` документ получил новый раздел «База знаний проекта (Project Wiki)»: он объявляет локальную вики в `docs/wiki/` главным источником правды об архитектуре и задаёт обязательный порядок работы — сначала оглавление вики и релевантные страницы (или скилл `wiki-query`), затем код; после правок кода — обновление затронутых страниц через `wiki-update`; для модулей, которых в вики нет, — `wiki-ingest`. Там же оговорено, что оглавление `docs/wiki/wiki/index.md` не хранится в git и перегенерируется командой `python3 docs/wiki/bin/generate-index.py`.

Снимок не переснимался: `raw/` неизменяем по правилам вики. При следующем ингесте `AGENTS.md` стоит положить новой версией снимка, чтобы номера строк снова соответствовали живому файлу.

> Verified ~2026-11: раздел присутствует в рабочем дереве `AGENTS.md` (строка 282 на момент проверки).

## Оценка AGENTS.md (пробелы)

Документ ссылается на `docs/mobile-release-notes-2026-11-11.md` как на «release notes mobile 0.1.36» (L280), тогда как сам файл в заголовке говорит `0.1.36`, в теле — `0.1.44`, а корневой README — `0.1.44`. Это единственное найденное расхождение метаданных; содержательных противоречий с README нет.

[^1]: raw/AGENTS.md §вступление L5-8 — "Self-hosted media streaming server: Go backend (Fiber + GORM + SQLite), React web client и Expo mobile client. Общий код — `packages/shared`."
[^2]: raw/AGENTS.md §«Backend» L41-43 — "Module: `flux`, не `flux-media-server`", "CGO обязателен для `mattn/go-sqlite3`", "SQLite WAL, `busy_timeout=5000`, `_txlock=immediate`"
[^3]: raw/AGENTS.md §«Shared» L93-94 — "Чистый TS без JSX, DOM, React Native и localStorage", "Рантайм-зависимости: `zod`, `@tanstack/react-query`, `toqr` (QR-матрица)"
[^4]: raw/AGENTS.md §«Web» L63-64 — "API same-origin (`/api`), `VITE_API_BASE` не используется", "Offline/downloads в web не поддерживаются осознанно"
[^5]: raw/AGENTS.md §заголовок L3 — "ОБЯЗАТЕЛЬНОЕ ПРАВИЛО: ВСЕГДА ПИСАТЬ ТОЛЬКО ПО-РУССКИ"
[^6]: raw/AGENTS.md §«Архитектура» L143 — "`app/app.go` — DI, маршруты, lifecycle (composition root)"
[^7]: raw/AGENTS.md §«Архитектура» L145-148 — "`handlers/` — Fiber-хендлеры", "`services/` — бизнес-логика; интерфейсы в `services/interfaces.go`", "ad-hoc миграции в `db.go` с версией в `schema_migrations`"
[^8]: raw/AGENTS.md §«Архитектура» L159-160 — "Очереди upload/transcode/extract стартуют после создания каталогов и валидации `contentDirs`; `Shutdown` ждёт скан и backfill dimensions."
[^9]: raw/AGENTS.md §«Архитектура» L150-153 — "persisted-значение (`storage.auto_cleanup_originals`) перекрывает YAML, конфиг остаётся fallback'ом"
[^10]: raw/AGENTS.md §«Web» L60-62 — "`src/routeTree.gen.ts` генерируется `tsr`; коммитится", "PWA service worker `src/sw.ts` обязан сохранять литерал `self.__WB_MANIFEST`"
[^11]: raw/AGENTS.md §«Mobile» L120-121 и §«Shared» L95 — "`@flux/shared` — единственный источник API/очереди/lyrics-логики", "Web-модули `src/core/*` — тонкие именованные реэкспорты shared"
[^12]: raw/AGENTS.md §«Mobile» L114-118 — "Сессия (access/refresh) — только SecureStore", "`AuthGate` защищает табы, публичная настройка сервера — `/server`"
[^13]: raw/AGENTS.md §«Версионирование» L221-227 [synthesis] — четыре правила версионирования по пакетам и синхронизация mobile
[^14]: raw/AGENTS.md §«Mobile» L122 — "текущий релиз 0.1.53"
