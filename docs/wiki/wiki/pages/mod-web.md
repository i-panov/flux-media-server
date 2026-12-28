---
title: mod-web — React-клиент
category: Modules
summary: Web-клиент на React 19 + Vite + Mantine + TanStack: features/api/routes/core, PWA, same-origin API и осознанный отказ от offline
tags: [module, web, react, vite, tanstack, pwa]
sources: [src-agents, src-readme, src-fixes-2026-11-25, src-device-code-auth]
created: 2026-11-30
updated: 2026-12-27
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
- **Offline и downloads отсутствуют осознанно**, как и PiP.[^8] Скачивание оригинала файлом есть с 2026-12-18: кнопка «Скачать» на странице видео (`DownloadMediaButton`) получает signed URL через `POST /api/media/stream-sign` (apiFetch обновляет истёкшую access-куку), затем кликает по same-origin `/api/stream/{id}` с `download`; fallback имени файла — `downloadFilename`; в ТВ-режиме скрыта. Скорость видео есть с 2026-12-09: селектор под плеером (`VideoSpeedSelect`), выбор запоминается в `localStorage` (`flux.video.rate`) — паритет с mobile.
- **Доменная логика не дублируется** — она приходит из [[mod-shared](pages/mod-shared.md)] через `src/core/*`.[^9]

## Вход по коду и устройства

Кроме OTP, web умеет вход по QR: `/login` даёт «Войти по QR-коду», `/activate` подтверждает устройство с показом его имени и платформы, а `/settings` показывает список активных устройств с возможностью отзыва.[^10] Детали потока — [[flow-device-code-auth](pages/flow-device-code-auth.md)], поверхность эндпоинтов — [[api-auth-device](pages/api-auth-device.md)].

## Инварианты и уточнения

- **Дизайн-система (2026-12-24):** motion-токены и `prefers-reduced-motion`, ховер/нажатие карточек, `EmptyState` с иконкой/действием, скелетоны с тем же aspect ratio, heart-pop/статус-анимации, active-индикаторы навигации, цикл темы `auto/light/dark`, confirm-модалка отзыва устройства, sticky-бар аудиоплеера.

- **Purge в корзине требует подтверждения:** безвозвратное удаление больше не срабатывает одним кликом.[^11]
- **SW работает network-first:** на deep link в offline отдаётся precached `index.html`, статика определяется по расширениям, а не по точке в пути, и SW её не перехватывает.[^12] Это кеш оболочки — он не отменяет [[dec-web-no-offline](pages/dec-web-no-offline.md)].
- **Ошибка фонового refetch детали не размонтирует играющий плеер,** а состояние ошибки медиа привязано к `mediaId` — переход 1 → 2 не показывает «битый файл».[^13]
- **Инвалидации избранного/прогресса/lyrics** выполняются после метаданных, тегов, корзины и обложки из кадра.[^14]
- **Плейлист «Избранное» аудио доступен в ТВ:** вход `FavoriteAudioLink` и страница `/audio/favorites` зарегистрированы в spatial-навигации (`useTVFocusable`/`TVFocusScope`), ошибка фонового refetch не скрывает уже загруженный список.
- **`MAX_UPLOAD_BYTES` проверяется до POST,** в том числе при retry/force.[^15]

## Appearances in Sources

- [[src-agents](pages/src-agents.md)] — команды, структура `src/`, инварианты PWA и same-origin
- [[src-readme](pages/src-readme.md)] — статус клиента, перечень функций, ограничения
- [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] — purge-модалка, SW, инвалидации
- [[src-device-code-auth](pages/src-device-code-auth.md)] — `/login`, `/activate`, устройства

## Ревью 2026-12-26 (исправлено 2026-12-27)

Источник: `docs/review-2026-12-26.md`, `docs/STATE.md` §2.1.

- Коллекции и каталог за пределами первых 50: страница коллекции читает `GET /collections/:id`, пикеры/селекторы используют все страницы (`useAllCollections`/`useAllWorks`/`useAllFranchises`).
- Опрос загрузок использует shared `pollUploadStatus`; при исчерпании ретраев job не забывается и «Повторить» продолжает опрос; ошибка connectionLost переведена.
- Прогресс: порог «просмотрено» 90% и resume через `buildProgressPayload`/`resumePosition`; досмотренное видео не открывается на последней секунде.
- TV: стрелки на `/player` обрабатывает только spatial-корень (нет двойного seek/громкости).
- Прочее: принудительный разлогин чистит очередь; QR-поллинг терпит транзиентные сбои; код активации удаляется из sessionStorage; `play()` AbortError/NotAllowedError не показывает ошибку; origin проверяется у ссылки скачивания; мини-плеер «Очистить очередь»; i18n клипа/групп тегов/оригиналов.

- Второй проход: отдельная ошибка дорожки субтитров без перемонтирования video, кнопка субтитров в TV-OSD; upload health-лимит и 413-retry; история shuffle в previous.

## Related Concepts

- [[dec-web-no-offline](pages/dec-web-no-offline.md)] — почему web не поддерживает offline
- [[mod-shared](pages/mod-shared.md)] — источник контрактов и query-логики
- [[mod-backend](pages/mod-backend.md)] — API, к которому обращается клиент
- [[mod-mobile](pages/mod-mobile.md)] — второй клиент, где offline реализован
- [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] — источник уточнений выше
- [[flow-device-code-auth](pages/flow-device-code-auth.md)] — вход по коду, в который встроен web

[^1]: [[src-agents](pages/src-agents.md)] §«Структура» L14 — "web/ React 19 + TypeScript + Vite + Mantine + TanStack"
[^2]: [[src-readme](pages/src-readme.md)] §«Что готово» L11 — "основной, production-ready" и перечень возможностей web
[^3]: [[src-agents](pages/src-agents.md)] §«Архитектура» L164-170 [synthesis] — состав features/, api/, routes/, core/, locales/, e2e/
[^4]: [[src-agents](pages/src-agents.md)] §«Web» L51, L60 — "npm run build # tsr generate + tsc + vite build + .br/.gz", "`src/routeTree.gen.ts` генерируется `tsr`; коммитится"
[^5]: [[src-agents](pages/src-agents.md)] §«Web» L63 — "API same-origin (`/api`), `VITE_API_BASE` не используется"
[^6]: [[src-agents](pages/src-agents.md)] §«Ключевые паттерны» L208-209 — "Web-запросы — только через `apiFetch`/`apiFetchBlob`; сырой `fetch` в компонентах запрещён (кроме транспорта)"
[^7]: [[src-agents](pages/src-agents.md)] §«Web» L61-62 — "PWA service worker `src/sw.ts` обязан сохранять литерал `self.__WB_MANIFEST`"
[^8]: [[src-agents](pages/src-agents.md)] §«Web» L64 и [[src-readme](pages/src-readme.md)] §«Что готово» L15-16 — "Offline/downloads в web не поддерживаются осознанно", "Ограничения web: нет offline/downloads, скорости/PiP и пользовательского скачивания видео" (снимок до 2026-12-09; скорость видео с тех пор появилась — см. тело страницы)
[^9]: [[src-agents](pages/src-agents.md)] §«Shared» L95 — "Web-модули `src/core/*` — тонкие именованные реэкспорты shared"
[^10]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Клиенты» L67-68 — "Web: `/login` → «Войти по QR-коду»; `/activate` — подтверждение с показом имени/платформы; `/settings` — список устройств и отзыв."
[^11]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Web» L83-84 — "Подтверждение безвозвратного purge в корзине (раньше удалялось одним кликом)."
[^12]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«По замечаниям повторного ревью» L159-160 — "SW: network-first с fallback на precached `index.html`; статика определяется по расширениям, а не по точке в пути."
[^13]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Web» L82, L88-89 — "Ошибка фонового refetch детали больше не размонтирует играющий плеер", "Состояние ошибки медиа привязано к `mediaId`"
[^14]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Web» L86-87 — "Инвалидации избранного/прогресса/lyrics после метаданных, тегов, корзины и обложки из кадра"
[^15]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Web» L85 — "Проверка `MAX_UPLOAD_BYTES` перед POST, в том числе при retry/force."
