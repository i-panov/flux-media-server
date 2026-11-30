---
title: mod-web — React-клиент
category: Modules
summary: Web-клиент на React 19 + Vite + Mantine + TanStack: features/api/routes/core, PWA, same-origin API и осознанный отказ от offline
tags: [module, web, react, vite, tanstack, pwa]
sources: [src-agents, src-readme]
created: 2026-11-30
updated: 2026-11-30
---

# mod-web — React-клиент

## Description

Web — основной и, по оценке README, production-ready клиент: React 19 + TypeScript + Vite + Mantine + TanStack.[^1] Он покрывает самый широкий набор функций — OTP-вход, видео/аудио/мемы, поиск и сортировку, плееры, очередь, lyrics, избранное, артистов, коллекции с bulk-операциями, загрузку, метаданные, корзину, админку, ТВ-режим, PWA и локали ru/en.[^2]

Внутри `web/src/` структура повторяет домены: `features/` (video, audio, player, collections, favorites, upload, admin, memes, trash, tv, settings, media), `api/` — TanStack Query-хуки и zod-схемы, `routes/` — TanStack Router с закрытым через `beforeLoad` маршрутом `/admin`, `core/` — тонкие реэкспорты `@flux/shared`, `locales/` — ru/en с fallback на `en`, `e2e/` — Playwright с застабленным API.[^3]

Сборка нетривиальна: `npm run build` прогоняет `tsr generate` + `tsc` + `vite build` и добавляет `.br`/`.gz`-артефакты, а сгенерированное дерево маршрутов `src/routeTree.gen.ts` коммитится в репозиторий.[^4]

## Границы и инварианты

- **API только same-origin** через `/api`; `VITE_API_BASE` не используется — продовый web и API живут на одном origin.[^5]
- **Запросы только через `apiFetch`/`apiFetchBlob`;** сырой `fetch` в компонентах запрещён, исключение — сам транспорт.[^6]
- **PWA service worker `src/sw.ts` обязан сохранять литерал `self.__WB_MANIFEST`** — иначе Workbox-инъекция манifest'а ломается.[^7]
- **Offline и downloads отсутствуют осознанно**, как и скорость/PiP и пользовательское скачивание видео.[^8]
- **Доменная логика не дублируется** — она приходит из [[mod-shared](pages/mod-shared.md)] через `src/core/*`.[^9]

## Appearances in Sources

- [[src-agents](pages/src-agents.md)] — команды, структура `src/`, инварианты PWA и same-origin
- [[src-readme](pages/src-readme.md)] — статус клиента, перечень функций, ограничения

## Related Concepts

- [[dec-web-no-offline](pages/dec-web-no-offline.md)] — почему web не поддерживает offline
- [[mod-shared](pages/mod-shared.md)] — источник контрактов и query-логики
- [[mod-backend](pages/mod-backend.md)] — API, к которому обращается клиент
- [[mod-mobile](pages/mod-mobile.md)] — второй клиент, где offline реализован

[^1]: [[src-agents](pages/src-agents.md)] §«Структура» L14 — "web/ React 19 + TypeScript + Vite + Mantine + TanStack"
[^2]: [[src-readme](pages/src-readme.md)] §«Что готово» L11 — "основной, production-ready" и перечень возможностей web
[^3]: [[src-agents](pages/src-agents.md)] §«Архитектура» L164-170 [synthesis] — состав features/, api/, routes/, core/, locales/, e2e/
[^4]: [[src-agents](pages/src-agents.md)] §«Web» L51, L60 — "npm run build # tsr generate + tsc + vite build + .br/.gz", "`src/routeTree.gen.ts` генерируется `tsr`; коммитится"
[^5]: [[src-agents](pages/src-agents.md)] §«Web» L63 — "API same-origin (`/api`), `VITE_API_BASE` не используется"
[^6]: [[src-agents](pages/src-agents.md)] §«Ключевые паттерны» L208-209 — "Web-запросы — только через `apiFetch`/`apiFetchBlob`; сырой `fetch` в компонентах запрещён (кроме транспорта)"
[^7]: [[src-agents](pages/src-agents.md)] §«Web» L61-62 — "PWA service worker `src/sw.ts` обязан сохранять литерал `self.__WB_MANIFEST`"
[^8]: [[src-agents](pages/src-agents.md)] §«Web» L64 и [[src-readme](pages/src-readme.md)] §«Что готово» L15-16 — "Offline/downloads в web не поддерживаются осознанно", "Ограничения web: нет offline/downloads, скорости/PiP и пользовательского скачивания видео"
[^9]: [[src-agents](pages/src-agents.md)] §«Shared» L95 — "Web-модули `src/core/*` — тонкие именованные реэкспорты shared"
