---
title: mod-mobile — Expo-клиент
category: Modules
summary: Mobile на Expo + expo-router: маршруты app/, SecureStore-сессия, AuthGate, offline-скачивания, плеер и очередь, 22 Maestro-flow (все прогнаны локально 2026-12-10)
tags: [module, mobile, expo, react-native, secure-store]
sources: [src-agents, src-readme, src-fixes-2026-11-25, src-device-code-auth]
created: 2026-11-30
updated: 2026-12-27
---

# mod-mobile — Expo-клиент

## Description

Mobile — Expo-приложение на expo-router с паритетом основных функций web: OTP-вход, видео (поиск и сортировка, детали, плеер, resume, скорость, fullscreen, PiP), аудио (поиск и сортировка, очередь, shuffle/repeat, фон и lock screen, lyrics, артисты), библиотека (continue watching, избранное, коллекции с bulk, корзина), загрузка и метаданные, offline-скачивание и экспорт, тема и локали ru/en.[^1] Текущий релиз — 0.1.65 (versionCode 83).[^2]

Маршруты описаны в `app/`: табы `(tabs)/{video,audio,memes,settings}`, плюс `index`, `login`, `server`, `video/[id]`, `audio/[id]`, `player`, `artists/{index,[id]}`, `collections/[id]`, `upload`, `trash`, `downloads`, `activate`, `devices`, `media/[id]/edit`.[^3] Доменная логика разложена по `src/`: `auth/` (сессия, logout, `SessionResetProvider`, `AuthGate`), `api/` (shared `CoreFetcher` + query-хуки), `media/` (`authSource`/`imageSource`, `useAuthImageSource`), `player/` (`AudioProvider`, `AudioBar`, `VideoPlayer`, очередь, прогресс, offline-source), `downloads/` (`DownloadProvider`, индекс, лимит кеша, экспорт), `collections/`, `artists/`, `upload/`, `lyrics/`, `theme/`, `i18n/`, `components/`.[^4]

## Границы и инварианты

- **Сессия (access/refresh) — только SecureStore.** Logout очищает query cache, очередь, downloads, токены и persisted state.[^5]
- **`AuthGate` защищает табы, включая Settings;** публичная настройка сервера — `/server` (`app/server.tsx`), доступна до входа.[^6]
- **Вход — OTP по email плюс QR/device-code** для TV/веб с подтверждением через `/activate`.[^7]
- **`@flux/shared` — единственный источник API/очереди/lyrics-логики;** fetch-контракты в mobile не дублируются.[^8]
- **`android/` и `ios/` генерируются** через `expo prebuild` и в git не входят.[^9]
- **Уведомление о загрузке:** `src/upload/uploadNotifications.ts` на
  `expo-notifications` показывает прогресс пачки («N из M · %»), снимается
  по завершении; уход с экрана по-прежнему отменяет загрузки.
- **Self-signed TLS:** Android доверяет user-CA через плагин `withSelfSignedTrust` (network-security-config, проверка сертификатов не отключается); на iOS сертификат ставится профилем.
- **Offline-lyrics:** текст и перевод кешируются в AsyncStorage (`src/storage/lyricsCache/*`); сеть — источник правды, кеш — fallback при ошибке запроса.
- **Анализ:** biome (extends web) + `eslint-config-expo` + sonarjs.[^10]
- **Dogfood-APK:** arm64-сборка ~30 МБ вместо ~92 МБ universal; подпись задаётся `FLUX_KEYSTORE_*`, без пути остаётся debug-подпись.[^11]

## Инварианты и уточнения

- **Субтитры — свой overlay** с парсером WebVTT в shared, потому что внешние `.vtt` expo-video не поддерживает; дорожки переключаются по CC.[^12]
- **Массовая разметка тегами** через мультивыбор в видео-вкладке и `/tags/bulk`.[^13]
- **Перед скачиванием** выполняется авторизованный запрос, поэтому истёкший access-токен обновляется обычным refresh-путём.[^14]
- **Поколение сессии** увеличивается при выходе, смене сервера и входе — см. [[dec-session-epoch](pages/dec-session-epoch.md)].[^15]
- **`AuthGate` различает `undefined` и `null`** и показывает «Повторить» при сетевой ошибке, а 401 от старого `/auth/me` при смене поколения больше не даёт экран ошибки.[^16] Без сохранённых access/refresh-токенов сессия сразу `null` без запроса `/auth/me` (не ждёт 5 с ретраев и не показывает ошибку недоступного сервера на холодном старте — сразу штатный вход); на экране ошибки показываются текст ошибки и текущий baseUrl; `RefreshError` 429/0 не ретраится пачкой (Verified 2026-12-16 по `mobile/src/auth/session.ts`, `mobile/src/components/AuthGate.tsx`).
- **Ошибка холодного старта (исправлено в 0.1.56):** AuthGate показывал экран «Ошибка» после 5 с загрузок, если сервер был недоступен, даже без токенов. Теперь без сохранённых access/refresh сессия сразу ведёт на логин без сетевого запроса.
- **Signed stream + нативный AudioPlaylist (0.1.58, доработки 0.1.62):** удалённый аудиопоток для нативной очереди идёт по короткоживущим HMAC-URL `/api/stream/{id}` (без Bearer в заголовках), JS держит скользящее окно `[prev?, current, next1, next2]` и подписанные URL в кэше с запасом по TTL; offline-треки — локальные `file://`. Recovery не зацикливается (повтор помечается один раз до смены трека/ручного retry), устаревший recovery после смены трека игнорируется, `forceReload` переподписывает URL, таймер обновляет подписи хвоста окна до истечения TTL, `pendingSeek` не затирается инкрементальным синком, внешняя пауза (lock screen) не отменяется следующим sync, история «Назад» пушится из `trackChanged`/controls.
- **Кнопка «Скачать как файл» на экране видео:** рядом с офлайн-кнопкой (`DownloadButton`) — `SaveFileButton` (`saveMediaFile`): preflight `/auth/me` обновляет сессию, `downloadAsync` проверяет HTTP-статус (тело ошибки не уходит в share sheet), временный каталог удаляется, на iOS `mimeType` не передаётся; защита от параллельного скачивания того же media.

- **Подтверждение чужого входа:** `/activate` принимает код из deep link или вручную, в настройках есть «Активные устройства» с отзывом; на TV deep link подтверждения скрыт, потому что профиль read-only.[^17] Детали — [[flow-device-code-auth](pages/flow-device-code-auth.md)].

## Инварианты дизайна (2026-12-24)

- **Motion/reduced-motion:** токены `motion` в `theme/tokens.ts`, `useReducedMotion` на `AccessibilityInfo`, анимации heart/нажатий/листов отключаются при reduced motion.
- **AppSheet:** единый bottom sheet (slide-up, ручка, safe-area, скролл, заголовок) для меню действий, очереди, тегов, обложки, добавления в коллекцию, массовых тегов и обрезки; `EmptyState`/`ErrorState` с иконками и действиями, скелетоны `MediaGrid`/`MediaList`/мемов. Полный плеер — sticky-заголовок с транспортом и адаптивная обложка.
- **Доступность:** тач-таргеты 44px (`UploadAction`, `VideoTabs`, `LinkDownloadCard`), long-press открывает меню действий при наличии кнопочной альтернативы, backdrop-цвета из токенов, статусы скачивания/избранного с объявлением состояния.

## Не проверено (важно)

22 Maestro-flow лежат в корневом `.maestro/` (18 телефонных + 4 TV); 2026-12-10 все 18 телефонных и 4 TV прогнаны локально на эмуляторах (`make mobile-maestro` + сид библиотеки и коллекции). Базовый прогон дал 6/18: flow писались под удалённый в 3f73959 экран «Библиотеки» — чинены селекторы (`media-row-*-title`, `settings-downloads/trash`, `upload-video`, диплинк коллекций). TV-флоу проверяют пультовую навигацию (`pressKey: Remote Dpad`): preferred focus в списке и OSD, seek ±10 c. По итогам прогонов исправлены два ТВ-дефекта: `useTVVideoRemote` понимал только `playPause`, поэтому раздельные `MEDIA_PLAY`/`MEDIA_PAUSE` (их tvos отдаёт как `play`/`pause`) игнорировались, и у play/pause в OSD не было `hasTVPreferredFocus`. Ручной Android e2e-workflow `.github/workflows/mobile-e2e.yml` в push/PR не входит (`workflow_dispatch`), TV-job — по input `tv`.[^18] Background audio, PiP и offline подтверждены только кодом и unit-тестами — не устройством.[^19]

## Appearances in Sources

- [[src-agents](pages/src-agents.md)] — команды, структура `app/` и `src/`, инварианты сессии
- [[src-readme](pages/src-readme.md)] — перечень функций, ограничения, сборка бандла
- [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] — субтитры, теги, сессия, мемы

## Ревью 2026-12-26 (исправлено 2026-12-27)

Источник: `docs/review-2026-12-26.md`, `docs/STATE.md` §2.1.

- Сессия: транспорт shared не удаляет токены до подтверждённого `onAuthFailure`; mobile чистит SecureStore в обработчике, таймаут refresh даёт `RefreshError(0)`.
- Опрос загрузок вынесен в shared `pollUploadStatus` (ретраи/бэкофф); при исчерпании job сохраняется, «Повторить» продолжает опрос без перезаливки.
- Коллекции/каталог: страница коллекции читает `GET /collections/:id`, иерархия и пикеры — все страницы (`fetchAllCollections`/`fetchAllWorks`/`fetchAllFranchises`).
- Видеоплеер: собственный полноэкранный Modal с `PlayerControls` и субтитрами (выбор дорожки не сбрасывается), системный fullscreen отключён; таймлайны видео/аудио поддерживают протяжку, кнопка CC 44 pt.
- Аудио: очередь ограничена 500 треками, снимок пишется с дебаунсом 400 мс; выбор дубликата — по `queueIndex`; очистка очереди и удаление скачанного — с подтверждением.
- Offline/экспорт: экран отсутствующей загрузки показывает кнопки вместо вечного спиннера; индекс не теряется при параллельном вытеснении; staging для share sheet не удаляется сразу.
- Прочее: приватные диапазоны URL, `TagsSheet` с ошибкой/retry, i18n `upload.connectionLost`.

- Второй проход: 79 Pressable получили accessibilityRole="button", удалены 5 мёртвых ключей i18n; upload/пикер берут лимит из health, 413 после preflight /auth/me; network-security-config сужен (user-CA только domain-config).

## Related Concepts

- [[mod-shared](pages/mod-shared.md)] — контракты, транспорт Bearer и очередь
- [[dec-shared-first](pages/dec-shared-first.md)] — почему mobile не дублирует логику
- [[mod-web](pages/mod-web.md)] — web-клиент, где offline отсутствует
- [[mod-backend](pages/mod-backend.md)] — API и очереди на стороне сервера
- [[dec-session-epoch](pages/dec-session-epoch.md)] — поколение сессии, которое увеличивает mobile

[^1]: [[src-readme](pages/src-readme.md)] §«Что готово» L12 [synthesis] — строка таблицы перечисляет OTP-вход, видео, аудио, библиотеку, загрузку, offline-скачивание, тему и локали
[^2]: [[src-agents](pages/src-agents.md)] §«Mobile» L122 — "текущий релиз 0.1.53"
[^3]: [[src-agents](pages/src-agents.md)] §«Архитектура» L174-177 — перечень маршрутов expo-router
[^4]: [[src-agents](pages/src-agents.md)] §«Архитектура» L178-188 [synthesis] — состав src/auth, src/api, src/media, src/player, src/downloads и доменных каталогов
[^5]: [[src-agents](pages/src-agents.md)] §«Mobile» L114-118 — "Сессия (access/refresh) — только SecureStore", "Logout очищает query cache, очередь, downloads, токены и persisted state"
[^6]: [[src-agents](pages/src-agents.md)] §«Mobile» L115-117 — "`AuthGate` защищает табы, публичная настройка сервера — `/server` (`app/server.tsx`, доступна до входа)"
[^7]: [[src-agents](pages/src-agents.md)] §«Mobile» L114-116 — "OTP-вход и QR/device-code (TV/веб, подтверждение через `/activate`)"
[^8]: [[src-agents](pages/src-agents.md)] §«Mobile» L120-121 — "`@flux/shared` — единственный источник API/очереди/lyrics-логики; не дублировать fetch-контракты в mobile"
[^9]: [[src-agents](pages/src-agents.md)] §«Mobile» L113 — "`android/` и `ios/` генерируются (`expo prebuild`) и в git не входят"
[^10]: [[src-agents](pages/src-agents.md)] §«Mobile» L119 — "Анализаторы: biome (extends web) + `eslint-config-expo` + sonarjs"
[^11]: [[src-agents](pages/src-agents.md)] §«Mobile» L132-137 — "Dogfood-APK (arm64, ~30 МБ вместо ~92 МБ universal)", "без пути остаётся debug-подпись для dogfood"
[^12]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Второй проход» L138-139 — "субтитры — свой overlay с парсером WebVTT в shared (внешние `.vtt` expo-video не поддерживает), переключение дорожек по CC"
[^13]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Второй проход» L139-140 — "массовая разметка тегами через мультивыбор в видео-вкладке и `/tags/bulk`"
[^14]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Mobile» L94-95 — "Перед скачиванием выполняется авторизованный запрос: истёкший access-токен обновляется через обычный refresh-путь."
[^15]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Сессия и авторизация» L35 — "Mobile увеличивает поколение при выходе, смене сервера и входе."
[^16]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«По замечаниям повторного ревью» L161-163 — "401 от старого `/auth/me` при смене поколения больше не даёт экран ошибки; `AuthGate` различает `undefined`/`null` и показывает «Повторить» при сетевой ошибке"
[^17]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Клиенты» L73-75 — "Mobile: `/activate` — подтверждение по deep link/коду; в настройках «Активные устройства» и отзыв; на TV deep link подтверждения скрыт (read-only профиль)."
[^18]: [[src-agents](pages/src-agents.md)] §«Mobile» L125-129 и [[src-readme](pages/src-readme.md)] §«Что готово» L19-23 — "Прогонов не было", "ещё не запускался; в push/PR не входит (`workflow_dispatch`)" (снимки до 2026-12-10; локальный прогон 18/18 — см. тело страницы)
[^19]: [[src-readme](pages/src-readme.md)] §«Что готово» L21-22 — "Background audio, PiP и offline подтверждены только кодом и unit-тестами"
