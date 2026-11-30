---
title: dec-shared-first — контракты в общем пакете
category: Decisions
summary: Решение держать API-контракты, очередь и lyrics-логику в packages/shared, а платформенные примитивы — в клиентах; тип reconstructed
tags: [decision, reconstructed, shared, architecture, contracts]
sources: [src-agents, src-fixes-2026-11-25]
created: 2026-11-30
updated: 2026-11-30
---

# dec-shared-first — контракты в общем пакете

**Тип:** reconstructed. Формального ADR нет; решение зафиксировано как правило в [[src-agents](pages/src-agents.md)] и подтверждается структурой репозитория.

## Решение

Единственный источник API-, очереди- и lyrics-логики — `packages/shared`. Mobile не дублирует fetch-контракты, web получает те же контракты через тонкие реэкспорты `src/core/*`.[^1] При этом shared остаётся платформенно-нейтральным: без React, DOM, React Native и localStorage, с зависимостями только `zod`, `@tanstack/react-query` и `toqr`.[^2]

Граница проведена явно: контракты и чистая логика trash/cover/metadata/upload/downloads живут в `packages/shared/src/api|core`, а XHR, FileSystem, SecureStore, React Query-хуки и UI остаются в клиентах.[^3] Платформенные различия инкапсулированы в `AuthTransport` (web-cookies против mobile-Bearer) и `KeyValueStore` (где хранится состояние).[^4]

Позже тот же курс распространили ещё на семь групп: схемы и запросы `tags`, `clip`, `mediaLoader`, `import`, `extract`, `catalog` и `admin` переехали в shared, а клиенты оставили только хуки, инвалидации и UX-политику.[^5]

## Почему так

Два клиента с одинаковой предметной областью — главный риск дублирования: расхождение контрактов проявилось бы как «в web работает, в mobile нет». Вынос логики в нейтральный пакет даёт единый источник правды и один набор тестов, а ограничение зависимостей не даёт пакету незаметно превратиться в клиентскую библиотеку.[^6] Транспорт вынесен в абстракцию именно потому, что web и mobile аутентифицируются по-разному, но остальная логика одинакова.

## Последствия

- **Плюс:** один набор zod-схем и query-логики; mobile и web нельзя рассинхронизировать незаметно.
- **Плюс:** shared тестируется отдельно (`npm run test -w @flux/shared`), не поднимая UI.
- **Минус:** любое ломающее изменение транспорта или моделей требует minor-бампа и обновления зависимостей web/mobile вместе с `package-lock.json`.[^7]
- **Минус:** платформенные примитивы нельзя «протащить» в shared, поэтому часть логики (XHR, FileSystem, SecureStore) осознанно остаётся в клиентах и не переиспользуется.

## Открытые вопросы

- Где проходит граница для новых фич: если логика требует и чистоты, и платформенного API, разрез делается по `AuthTransport`/`KeyValueStore` или появляется третья абстракция? В документации ответа нет.
- Как проверяется, что контракт действительно общий, а не «общий на бумаге»? Отдельного теста паритета контрактов в документах не описано.

## Appearances in Sources

- [[src-agents](pages/src-agents.md)] §«Shared», §«Ключевые паттерны», §«Mobile», §«Web» — правила и границы

## Related Concepts

- [[mod-shared](pages/mod-shared.md)] — сам пакет
- [[mod-web](pages/mod-web.md)] — потребитель через реэкспорты
- [[mod-mobile](pages/mod-mobile.md)] — потребитель через `CoreFetcher`
- [[dec-web-no-offline](pages/dec-web-no-offline.md)] — второе решение, где клиенты расходятся осознанно
- [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] — отчёт, зафиксировавший расширение контрактов

[^1]: [[src-agents](pages/src-agents.md)] §«Mobile» L120-121 и §«Shared» L95 — "`@flux/shared` — единственный источник API/очереди/lyrics-логики; не дублировать fetch-контракты в mobile", "Web-модули `src/core/*` — тонкие именованные реэкспорты shared"
[^2]: [[src-agents](pages/src-agents.md)] §«Shared» L93-94 — "Чистый TS без JSX, DOM, React Native и localStorage", "Рантайм-зависимости: `zod`, `@tanstack/react-query`, `toqr` (QR-матрица)"
[^3]: [[src-agents](pages/src-agents.md)] §«Ключевые паттерны» L215-217 — "Контракты и чистая логика trash/cover/metadata/upload/downloads живут в `packages/shared/src/api|core`; XHR, FileSystem, SecureStore, React Query hooks и UI остаются в клиентах"
[^4]: [[src-agents](pages/src-agents.md)] §«Ключевые паттерны» L214-215 — "платформенные различия — через `AuthTransport`/`KeyValueStore`"
[^5]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Второй проход» L127-130 — "Контракты `tags`, `clip`, `mediaLoader`, `import`, `extract`, `catalog` и `admin` переехали в `packages/shared` (схемы + запросы)."
[^6]: [[src-agents](pages/src-agents.md)] §«Shared» L87-91 [synthesis] — отдельные команды typecheck/lint/test для пакета
[^7]: [[src-agents](pages/src-agents.md)] §«Версионирование» L225-227 — "minor на ломающие транспорт/модели. При бампе обновить зависимости web/mobile и `package-lock.json`"
