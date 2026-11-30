---
title: Overview
tags: [overview, synthesis]
sources: [src-readme, src-agents]
updated: 2026-11-30
---

# Flux Media Server — Overview

> Эволюционирующий синтез всего, что есть в вики. Обновляется `wiki-ingest`, когда источники меняют понимание системы.

## Current Understanding

Flux — self-hosted медиа-сервер из четырёх частей: Go-бэкенд, React web-клиент, Expo mobile-клиент и платформенно-нейтральный пакет `packages/shared`, который держит контракты для обоих клиентов. Legacy `frontend/` на Flutter не развивается и служит только справочником функций.

Система устроена вокруг одного принципа: **вся предметная логика и все API-контракты живут в shared, а клиенты отличаются только платформенными примитивами** — транспортом аутентификации (`AuthTransport`), хранилищем состояния (`KeyValueStore`), UI и файловой системой. Backend — единственный владелец данных: Fiber-хендлеры делегируют в сервисы, сервисы — в репозитории, схема эволюционирует ad-hoc миграциями с версией в `schema_migrations`, а фоновую работу выполняют очереди upload/transcode/extract, стартующие после валидации каталогов.

Клиенты расходятся осознанно, а не случайно: offline/downloads реализованы только в mobile, потому что это отдельная модель данных (локальный индекс, лимит кеша, экспорт), а web сознательно остаётся тонким клиентом с API строго same-origin. Версионирование разнесено по пакетам: backend `1.0.x` в `cmd/server/main.go`, web и mobile — patch в `package.json`, mobile дополнительно синхронизирует `app.json` и `version-code`.

Документация честно фиксирует непроверенное: 18 Maestro-flow ни разу не прогонялись, ручной Android e2e-workflow не запускался, background audio/PiP/offline в mobile подтверждены только кодом и unit-тестами, реальный ТВ не проверялся.

## Open Questions

- Как откатываются ad-hoc миграции и что происходит при частично применённой миграции? ([[dec-sqlite-cgo](pages/dec-sqlite-cgo.md)])
- Где проходит граница для новой логики, которой нужны и чистота, и платформенное API? ([[dec-shared-first](pages/dec-shared-first.md)])
- Пересматривалось ли решение об отсутствии offline в web? ([[dec-web-no-offline](pages/dec-web-no-offline.md)])
- Что именно происходит в очередях upload/transcode/extract на уровне состояний и ретраев — в документах не описано. ([[mod-backend](pages/mod-backend.md)])
- Почему release-notes mobile упоминаются под тремя разными версиями (0.1.33 / 0.1.36 / 0.1.44)? Дрейф метаданных документации, не влияет на код.

## Key Entities / Concepts

**Модули:** [[mod-backend](pages/mod-backend.md)], [[mod-web](pages/mod-web.md)], [[mod-mobile](pages/mod-mobile.md)], [[mod-shared](pages/mod-shared.md)].

**Решения:** [[dec-shared-first](pages/dec-shared-first.md)], [[dec-sqlite-cgo](pages/dec-sqlite-cgo.md)], [[dec-web-no-offline](pages/dec-web-no-offline.md)].

**Источники:** [[src-readme](pages/src-readme.md)], [[src-agents](pages/src-agents.md)].
