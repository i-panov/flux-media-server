---
title: dec-web-no-offline — web без offline и downloads
category: Decisions
summary: Осознанный отказ от offline/downloads в web при наличии их в mobile; API строго same-origin, PWA кеширует только оболочку; скорость видео есть с 2026-12-09, PiP нет
tags: [decision, reconstructed, web, offline, api, pwa]
sources: [src-agents, src-readme, src-fixes-2026-11-25]
created: 2026-11-30
updated: 2026-12-10
---

# dec-web-no-offline — web без offline и downloads

**Тип:** reconstructed. Формального ADR нет; решение зафиксировано как правило в [[src-agents](pages/src-agents.md)] и как ограничение в [[src-readme](pages/src-readme.md)].

## Решение

Web-клиент **осознанно** не поддерживает offline и downloads.[^1] Дополнительно в нём нет PiP и пользовательского скачивания видео, а виртуализация длинных списков частичная.[^2] Скорость воспроизведения появилась 2026-12-09 (`VideoSpeedSelect`, выбор в `localStorage`), поэтому исходное «нет скорости/PiP» устарело в части скорости. При этом offline-скачивание и экспорт реализованы в mobile — то есть offline является функцией мобильного клиента, а не свойством системы.[^3]

Второе связанное решение: web ходит в API строго same-origin через `/api`, `VITE_API_BASE` не используется.[^4] PWA-часть отвечает только за оболочку: service worker `src/sw.ts` обязан сохранять литерал `self.__WB_MANIFEST`.[^5]

Уточнение: PWA при этом умеет отдавать precached `index.html` на deep link в offline, а статику определяет по расширениям и не перехватывает.[^6] Это кеш оболочки, а не медиа — отсутствие offline/downloads остаётся в силе.

## Почему так

Offline-режим — это не «ещё одна фича», а отдельная модель данных: локальный индекс, лимит кеша, разрешение конфликтов, экспорт. В mobile для этого есть `DownloadProvider`, индекс, лимит кеша и экспорт,[^7] а в web такого слоя нет. Держать два offline-стека — значит удвоить самую дорогую в поддержке часть и получить расхождение поведения между клиентами. Решение «offline только в mobile» концентрирует сложность в одном месте.

Same-origin API дополнительно упрощает модель безопасности: cookies живут на том же origin, CORS не нужен, а в dev-режиме прокси Vite `/api → :8080` воспроизводит продовую топологию.[^8]

## Последствия

- **Плюс:** web остаётся тонким клиентом без локального хранилища медиа и без синхронизации.
- **Плюс:** одна модель аутентификации для браузера — cookies на своём origin.
- **Минус:** web бесполезен без доступного сервера; PWA-кеш не спасает при потере сети.
- **Минус:** пользователю, работающему с ноутбука, offline-сценарий недоступен — только через mobile.
- **Минус:** отсутствие PiP в web (скорость с 2026-12-09 есть) — расхождение функциональности между клиентами, которое приходится явно документировать.[^2]

## Открытые вопросы

- Появится ли offline в web при появлении локального хранилища в браузере — решение не пересматривалось в документах.
- Частичная виртуализация длинных списков в web названа ограничением, но без плана — неясно, считается ли это долгом.[^2]

## Appearances in Sources

- [[src-agents](pages/src-agents.md)] §«Web» — same-origin, отсутствие offline, PWA-литерал
- [[src-readme](pages/src-readme.md)] §«Что готово» — ограничения web и функции mobile

## Related Concepts

- [[mod-web](pages/mod-web.md)] — клиент, на который распространяется решение
- [[mod-mobile](pages/mod-mobile.md)] — клиент, где offline реализован
- [[dec-shared-first](pages/dec-shared-first.md)] — что всё-таки остаётся общим между клиентами
- [[mod-shared](pages/mod-shared.md)] — контракты, включая чистую логику downloads
- [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] — отчёт, уточнивший поведение PWA в offline

[^1]: [[src-agents](pages/src-agents.md)] §«Web» L64 — "Offline/downloads в web не поддерживаются осознанно"
[^2]: [[src-readme](pages/src-readme.md)] §«Что готово» L15-17 — "Ограничения web: нет offline/downloads, скорости/PiP и пользовательского скачивания видео. Виртуализация длинных списков частичная." (снимок до 2026-12-09; скорость видео с тех пор появилась — см. тело страницы)
[^3]: [[src-readme](pages/src-readme.md)] §«Что готово» L12 — "offline-скачивание и экспорт" в перечне возможностей mobile
[^4]: [[src-agents](pages/src-agents.md)] §«Web» L63 — "API same-origin (`/api`), `VITE_API_BASE` не используется"
[^5]: [[src-agents](pages/src-agents.md)] §«Web» L61-62 — "PWA service worker `src/sw.ts` обязан сохранять литерал `self.__WB_MANIFEST`"
[^6]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Web» L90 и §«По замечаниям повторного ревью» L159-160 — "PWA отдаёт precached `index.html` на deep link в offline", "SW: network-first с fallback на precached `index.html`"
[^7]: [[src-agents](pages/src-agents.md)] §«Архитектура» L184 — "`src/downloads/` — `DownloadProvider`, индекс, лимит кеша, экспорт"
[^8]: [[src-readme](pages/src-readme.md)] §«Web» L55 — "Vite: `http://127.0.0.1:5173`, `/api` проксируется на `:8080`"
