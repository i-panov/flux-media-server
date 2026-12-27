---
title: mod-shared — платформенно-нейтральный пакет
category: Modules
summary: packages/shared: apiFetch, apiFetchText и ApiError, auth-контракт и транспорт, media-схемы, query client и KeyValueStore — единственный источник контрактов для web и mobile
tags: [module, shared, typescript, contracts, transport]
sources: [src-agents, src-fixes-2026-11-25]
created: 2026-11-30
updated: 2026-12-27
---

# mod-shared — платформенно-нейтральный пакет

## Description

`packages/shared` — единственный источник API-, очереди- и lyrics-логики для обоих клиентов.[^1] Внутри `src/`: `api/` (`apiFetch`/`apiFetchBlob`/`apiFetchText`, `ApiError`, auth-контракт, транспорт web-cookies / mobile-Bearer, `RefreshError`, `signStreams` для signed stream URL), `core/` (media-схемы, fetch, format, search, debounce, progressGates — гейты shouldSave/shouldDelete/isCompleted/resumePosition/buildProgressPayload, переехали из mobile), а также `query.ts` и `storage.ts` — общий query client и `KeyValueStore`.[^2]

Пакет намеренно ограничен в зависимостях: чистый TypeScript без JSX, DOM, React Native и localStorage,[^3] рантайм-зависимости — только `zod`, `@tanstack/react-query` и `toqr` (QR-матрица).[^4] Платформенные различия не размазываются по коду, а инкапсулируются в двух абстракциях: `AuthTransport` (как передаются креденшелы) и `KeyValueStore` (где хранится состояние).[^5]

Граница проведена по принципу «чистая логика — в shared, платформенные примитивы — в клиентах»: контракты и чистая логика trash/cover/metadata/upload/downloads живут в `packages/shared/src/api|core`, а XHR, FileSystem, SecureStore, React Query-хуки и UI остаются в web и mobile.[^6] Web получает те же контракты через тонкие реэкспорты `src/core/*`.[^7]

## Границы и инварианты

- **Никаких React/DOM/RN-импортов** — иначе пакет перестанет быть платформенно-нейтральным.[^5]
- **Контракты не дублируются в клиентах** — mobile обязан использовать shared-`apiFetch`/`CoreFetcher`, а не собственные fetch-обёртки.[^8]
- **Версионирование:** `0.x.y`, patch на совместимые изменения, minor на ломающие транспорт или модели; при бампе нужно обновить зависимости web/mobile и `package-lock.json`.[^9]
- **Refresh-транспорт читает конверт `{data: {token, refresh_token}}`** (и поддерживает старый голый ответ): backend отдаёт успешные JSON через `response.OK`, поэтому парсер `createTokenTransport.refresh` без разворота давал `Token refresh failed: malformed response` (Verified 2026-12-16 по `packages/shared/src/api/transport.ts`). В мобильной сессии `RefreshError` 429/0 не повторяется пачкой — иначе повторы выжигали refresh-лимитер.

> Verified 2026-12-18: `packages/shared/package.json` → `0.3.0`; сборка и тесты пакета — `npm run typecheck|lint|test -w @flux/shared`.

- **`signStreams` (0.3.0):** батч `POST /media/stream-sign` режется на чанки по 8 id (лимит backend `maxStreamSignBatch`), результат типизирован как `Partial<Record<number, SignedStream>>` — backend пропускает удалённые id; тесты покрывают чанкинг, частичный ответ, ошибки и refresh после 401.
- **WebVTT:** numeric-сущности вне диапазона Unicode/суррогаты не роняют `parseWebVtt` — остаются как есть.

## Расширение контрактов

Курс «контракты в shared» не остался на четырёх модулях: в `packages/shared` переехали схемы и запросы для `tags`, `clip`, `mediaLoader`, `import`, `extract`, `catalog` и `admin`. Клиенты оставили только хуки, инвалидации и UX-политику, из-за чего `web/src/api` и `mobile/src/api` стали заметно тоньше.[^10]

Туда же попал парсер WebVTT: mobile рисует субтитры своим overlay, потому что внешние `.vtt` expo-video не поддерживает, а разбор формата логично держать вне платформы.[^11] В `packages/shared/src/api/client.ts` живёт и поколение сессии (`sessionEpoch` в `ApiConfig`) — см. [[dec-session-epoch](pages/dec-session-epoch.md)].[^12]

## Appearances in Sources

- [[src-agents](pages/src-agents.md)] — состав `src/`, ограничения зависимостей, версионирование, граница «логика vs платформа»
- [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] — переезд контрактов tags/clip/mediaLoader/import/extract/catalog/admin

## Ревью 2026-12-26 (исправлено 2026-12-27)

Источник: `docs/review-2026-12-26.md`, `docs/STATE.md` §2.1.

- `createTokenTransport` не удаляет токены по 401/400 refresh (чистка только после подтверждённого `onAuthFailure`), пишет пару в защищённом порядке; таймаут refresh -> `RefreshError(0)`.
- Добавлены `fetchCollection`, `fetchAllCollections`, `fetchAllWorks`, `fetchAllFranchises` и общий `pollUploadStatus`.
- Устаревшие `thumbnail_url`/`cover_url` убраны из `catalogMediaSchema`; WebVTT считает строки из пробелов разделителем cues.

- Второй проход: pickPreviousIndex учитывает историю shuffle; health.max_upload_size.

## Related Concepts

- [[dec-shared-first](pages/dec-shared-first.md)] — решение о едином источнике контрактов и его последствия
- [[mod-web](pages/mod-web.md)] — потребитель через реэкспорты `src/core/*`
- [[mod-mobile](pages/mod-mobile.md)] — потребитель через `CoreFetcher` и Bearer-транспорт
- [[mod-backend](pages/mod-backend.md)] — поставщик API, которому соответствуют схемы
- [[dec-session-epoch](pages/dec-session-epoch.md)] — механизм сессии, живущий в этом пакете

[^1]: [[src-agents](pages/src-agents.md)] §«Mobile» L120-121 — "`@flux/shared` — единственный источник API/очереди/lyrics-логики"
[^2]: [[src-agents](pages/src-agents.md)] §«Архитектура» L194-197 — "`api/` — `apiFetch`/`apiFetchBlob`, `ApiError`, auth-контракт, transport (web cookies / mobile Bearer), `RefreshError`", "`query.ts`, `storage.ts` — общий query client и `KeyValueStore`"
[^3]: [[src-agents](pages/src-agents.md)] §«Shared» L93 — "Чистый TS без JSX, DOM, React Native и localStorage"
[^4]: [[src-agents](pages/src-agents.md)] §«Shared» L94 — "Рантайм-зависимости: `zod`, `@tanstack/react-query`, `toqr` (QR-матрица)"
[^5]: [[src-agents](pages/src-agents.md)] §«Ключевые паттерны» L214-215 — "Shared не импортирует React/DOM/RN; платформенные различия — через `AuthTransport`/`KeyValueStore`"
[^6]: [[src-agents](pages/src-agents.md)] §«Ключевые паттерны» L215-217 — "Контракты и чистая логика trash/cover/metadata/upload/downloads живут в `packages/shared/src/api|core`; XHR, FileSystem, SecureStore, React Query hooks и UI остаются в клиентах"
[^7]: [[src-agents](pages/src-agents.md)] §«Shared» L95 — "Web-модули `src/core/*` — тонкие именованные реэкспорты shared"
[^8]: [[src-agents](pages/src-agents.md)] §«Ключевые паттерны» L212-213 — "Mobile-запросы — через shared `apiFetch`/`CoreFetcher`; очередь, progress и lyrics-логика не дублируются в mobile"
[^9]: [[src-agents](pages/src-agents.md)] §«Версионирование» L225-227 — "`packages/shared/`: `0.x.y`; patch на совместимые изменения, minor на ломающие транспорт/модели. При бампе обновить зависимости web/mobile и `package-lock.json`"
[^10]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Второй проход» L127-130 — "Контракты `tags`, `clip`, `mediaLoader`, `import`, `extract`, `catalog` и `admin` переехали в `packages/shared`... Клиенты оставили только хуки, инвалидации и UX-политику"
[^11]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Второй проход» L138-139 — "субтитры — свой overlay с парсером WebVTT в shared"
[^12]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Сессия и авторизация» L33-34 — "Общий refresh привязан к **поколению сессии** (`ApiConfig.sessionEpoch`)"
