# STATE — Flux Media Server

Единственный файл «где мы и что дальше». Всё остальное в `docs/` —
исторические отчёты и release notes; планы и handoff'ы прошлых циклов
удалены (история в git). База знаний — вики в `docs/wiki/` (перед чтением:
`python3 docs/wiki/bin/generate-index.py`).

## 1. Что это и как поднять

Self-hosted медиа-сервер: Go-бэкенд (Fiber + GORM + SQLite, CGO), web-клиент
(React 19 + Mantine + TanStack), mobile (Expo + expo-router) и общий
`packages/shared` с контрактами для обоих клиентов.

```bash
npm ci                                   # один раз из корня
cd backend && go run ./cmd/server -config configs/config.yaml   # :8080
cd web && npm run dev                    # :5173, proxy /api → :8080
cd backend && docker compose up -d       # прод-путь, host :${HOST_PORT:-8095}
```

Локальный Go: `export PATH=/usr/local/go/bin:$PATH GOTOOLCHAIN=local` —
иначе `go` пытается скачать toolchain и падает без сети.

## 2. Состояние на 2026-12-24

## 2.1. Ревью 2026-12-26 — исправления (2026-12-27)

Закрыты P1 и все 12 P2 из `docs/review-2026-12-26.md`, плюс часть P3.
Версии: backend **1.0.51**, shared **0.3.2**, web **0.1.62**, mobile
**0.1.65** (versionCode 83).

- **P1 аудиоклипы:** публикуются в `media.audio_path` через
  `publishLoaderFile`, отмена отменяет дочернее задание, ошибки без путей,
  `safeClipFilename` чистит управляющие символы; `OriginalDelete` не удаляет
  файл с живой/trashed записью Media.
- **Миграции:** перед goose-миграциями автоматический бэкап файловой SQLite
  (`VACUUM INTO`, 3 последних); production больше не запускает GORM
  `AutoMigrate` — схема на goose (v18: `media.file_mtime`,
  `refresh_tokens.rotated_to`), `FinalizeSchema` оставляет индексы/сиды/
  триггеры. Существующие БД теперь получают миграции новее v17.
- **Скан:** быстрый пропуск неизменившегося файла по size+mtime; интервал по
  умолчанию 900 с (пример конфига тоже), дефолты пустой секции `scanner`;
  новый каталог с готовыми файлами индексируется `ScanPath` из watcher;
  ffprobe под `fileMu` с таймаутом; резерв publishing-пути при upload.
- **Раздача:** общий `sendFilePath` с `EscapedPath` для субтитров, превью,
  обложек, SPA, оригинала и обложки артиста; `/API/...` -> JSON 404;
  Content-Disposition без управляющих символов.
- **Auth:** AuthMiddleware проверяет живую сессию по `sid` с TTL 10 с и
  кэширует `is_admin`; Refresh различает 401 и сбой БД (500), ротация
  идемпотентна в окне перекрытия (детерминированный refresh из старого
  токена, без скрытых веток); `device_id` валидируется до OTP; pepper
  выводится HMAC из jwt_secret; OTP-хранилище вытесняет старую запись,
  lockout снимается перевыпуском; каскад удаления чистит `device_auths`.
- **HTTP/ffmpeg:** лимитеры на `/clip`, `/auth/me`, `/auth/devices`;
  валидация X-Request-ID; IPv6 ключ лимитера /64; WriteTimeout 60 мин;
  ffmpeg с `-protocol_whitelist file`; `io.ReadFull` в detectImageFormat;
  атомарная обложка из кадра; курсор backfill размеров; Direct-ошибки не
  ретраятся; краш после Create распознаётся как свой media_id; panic-recover
  периодических проходов.
- **Данные/API:** 500 при сбое чтения lyrics; системные format-теги не
  удаляются; Stats чужой коллекции -> 404; имена коллекций trim/255;
  сортировка `COLLATE NOCASE`; `resetEpisodesToMovies` через `Unscoped`;
  порядок ошибок favorite, tie-breaker progress.
- **Upload:** потоковый multipart (`StreamRequestBody` + `multipart.NewReader`)
  пишет сразу во временный файл, проверяет лимит по ходу; `media_type`
  сверяется с расширением; публикация без перезаписи/резервирование пути.
- **Frontend P2:** mobile transport не удаляет токены до подтверждённого
  `onAuthFailure` (mobile чистит SecureStore в обработчике); таймаут refresh
  -> `RefreshError(0)`; атомарная запись пары; `GET /collections/:id` +
  `fetchCollection`/`fetchAllCollections`/`fetchAllWorks`/`fetchAllFranchises`
  для страниц и селекторов за пределами первых 50; общий `pollUploadStatus` в
  shared с ретраями/бэкоффом (web и mobile не забывают job при обрыве);
  mobile: собственный полноэкранный Modal с контролами и субтитрами (системный
  fullscreen отключён); web TV: стрелки на странице аудиоплеера обрабатывает
  только spatial-корень; web порог «просмотрено» 90% через shared.
- **P3 (выборочно):** `isPrivateServerUrl` покрывает CGNAT/link-local/ULA;
  очередь аудио mobile ограничена 500 и пишется с дебаунсом 400 мс; выбор
  дубликата в очереди по `queueIndex`; подтверждения очистки очереди и
  удаления скачанного; offline-экран без записи в индексе; гонка квоты и
  staging share sheet; ошибка TagsSheet с retry; web: QR-поллинг терпит
  сбои, код активации удаляется из sessionStorage, принудительный разлогин
  чистит очередь, origin проверяется у download URL, `play()` AbortError не
  ошибка, мини-плеер «Очистить очередь»; i18n клипа/групп тегов/оригиналов;
  каталог: убраны устаревшие `thumbnail_url/cover_url` из схемы, WebVTT
  пробельные строки; инфра: Semgrep ERROR, pinned govulncheck, Dependabot
  backend compose, `fileURLToPath`, loopback media-loader, phone Maestro
  пропускает tv-*.
- **Второй проход P3 (2026-12-27):** закрыты остальные находки ревью —
  RequestCode отправляет SMTP асинхронно (единый ответ/время), `public_url`
  задокументирован для HTTPS-прокси; work Get собирается одним запросом за
  сезоны, скрывает медиа в корзине (включая франшизы), добавлен
  `GET /works/:id/items` с пагинацией (web/mobile страница произведения
  переведена на него); валидация каталога (trim/лимиты/
  http(s) URL), миграционные обёртки RunV* и старый runVersion удалены,
  `dropIndexesOnColumn` пропускает системные индексы; `OriginalsStatus`
  без N+1, очереди различают «не найдено»/сбой БД, error-пути `New`
  останавливают очереди; upload держит publishing-резерв до записи Media;
  health отдаёт `max_upload_size`, upload ретраит 413 после preflight
  `/auth/me` (web/mobile), лимит берётся из health; shared WebVTT/схема,
  pickPreviousIndex идёт по истории shuffle (web ведёт историю); web:
  отдельная ошибка дорожки субтитров (без перемонтирования video), TV-OSD
  кнопка субтитров, 413-retry, health-лимит; mobile: 79 Pressable получили
  accessibilityRole="button", удалены 5 мёртвых i18n-ключей; инфра:
  MEDIA_LOADER_REF закреплён на SHA, network-security-config сужен до
  domain-config с user-CA для localhost/10.0.2.2/env-хоста.
- **Не сделано / не проверено:** остальные P3 (TV-субтитры и отдельная
  обработка ошибки дорожки в web, drag-таймлайны на устройстве, 79
  проверки на устройстве/эмуляторе (fullscreen/subtitles/touch/
  reduced-motion, network-security-config), Maestro, APK 0.1.65 не
  пересобирался. Публичная страница произведения получает эпизоды
  постранично из `GET /works/:id/items` (админ — полный ответ с items для
  редактора). Гейты: backend/internal, shared 196, web 260, mobile 408,
  typecheck/lint/knip, Playwright player/tv-video/design 15 passed.



- Ветка `master`; изменения этого цикла (каркас очередей, goose-миграции,
  пикеры mobile) закоммичены и запушены.
- Версии: backend **1.0.49**, web **0.1.60**, mobile **0.1.63**
  (versionCode 81), shared **0.3.0**.
- Гейты зелёные: backend 13 пакетов, shared 193 теста, web 260 тестов
  (`lint` без ошибок и предупреждений, `knip` чист), mobile 408 тестов,
  `golangci-lint` 0 issues, `gofmt`/`go vet` чисто.
- Аудио-плейлисты и целостность стриминга (2026-12-17): «Избранное» —
  отдельный плейлист-экран (`/audio/favorites` в web и mobile), клик в нём
  запускает очередь из всех избранных; основной каталог показывает все
  треки, включая избранные. Стриминг экранирует путь для `SendFile`
  (имена с `%`, `#`, `?`), а media-loader сохраняет импортированное аудио
  сразу в `audio_path`, не оставляя его в `originals`; существовавшие
  записи с путями из `originals` и `%20` перенесены/исправлены в данных.
- Signed stream URL (backend 1.0.47, mobile 0.1.59): нативный
  `AudioPlaylist` получает короткоживущие HMAC-URL `/api/stream/{id}`
  вместо Bearer-заголовков; JS держит окно `[prev?, current, next1, next2]`,
  подписанные URL в кэше с запасом по TTL, offline — локальные `file://`.
  `SignedStream` проверяет существование пользователя `uid` и живую
  сессию устройства `sid` (logout/revoke устройства закрывают ссылки сразу),
  поэтому удаление пользователя тоже закрывает доступ сразу, а не по `exp`.
  На iOS при обрезке головы окна — полная пересборка с `pendingSeek`
  (remove до текущего пересобирает `AVQueuePlayer`); на Android —
  инкрементально. Прокси перед backend не должен логировать query
  для `/api/stream/` (подпись живёт в URL до `exp`).
- Правки по ревью 2026-12-18 (backend 1.0.49, shared 0.3.0, web 0.1.59,
  mobile 0.1.62): recovery окна AudioPlaylist не зацикливается и не
  применяется к новому треку, `forceReload` переподписывает URL, таймер
  ротации подписей хвоста окна, сохранение `pendingSeek`, внешняя пауза не
  отменяется sync, история «Назад» пушится, гонка прогресса при нативном
  переходе закрыта, `saveMediaFile` проверяет HTTP-статус и чистит staging
  (mobile); web-кнопка скачивания идёт через `signStreams`, ТВ-фокус
  «Избранного», fallback имени файла, ошибка refetch не скрывает список;
  backend: signed URL привязан к сессии устройства, media-loader публикует
  без перезаписи/резервирует путь/нормализует Content-Type; shared:
  чанкинг `signStreams` по 8 и `Partial`-результат, `parseWebVtt` не падает
  на битых numeric-сущностях; тесты и вики обновлены.

- Дизайн-полировка по Open UI (2026-12-24, web 0.1.60, mobile 0.1.63/81):
  motion-токены + reduced-motion (CSS `prefers-reduced-motion` и
  `AccessibilityInfo.isReduceMotionEnabled`), hover/pressed на карточках,
  heart-pop и статус-анимации, EmptyState в web/mobile и скелетоны сеток
  без layout shift, `AppSheet` (slide-up, safe-area, скролл, группы действий)
  на mobile, тач-таргеты 44px, токенизация backdrop/цветов, confirm-модалка
  отзыва устройства, active-индикаторы в навигации, цикл темы
  auto/light/dark, sticky-бар компактного плеера в web, адаптивная обложка
  плеера mobile, long-press меню действий на карточках/строках.
  Playwright: touch, keyboard и reduced-motion сценарии в
  `web/e2e/design.spec.ts` (3 passed); `video`/`memes`/`settings`/`player`/`audio` e2e зелёные (29 passed).
  Дополнительно закрыты остальные EmptyState/ErrorState (сериалы, франшизы,
  артист, коллекции, очередь, админ-таблицы), все mobile bottom-sheet'ы
  (`AudioQueueSheet`, `TagsSheet`, `ChangeCoverSheet`, `AddToCollectionSheet`,
  `BulkTagsSheet`, `ClipSheet`) переведены на `AppSheet`; полный плеер mobile
  получил sticky-заголовок с транспортом/текстом и адаптивную обложку,
  `AudioPlayerControls` — карточную группировку, web — Card-хиро, бейдж
  «Сейчас играет», избранное и адаптивный мини-плеер. Mobile: проверки
  reduced-motion/touch-токенов в `motion.test.ts` и `appSheetMotion.test.ts`
  (408 тестов); проверка на устройстве/эмуляторе не запускалась (эмулятор
  занят другим агентом).

## 3. Что сделано (крупными блоками)

Подробности — на страницах вики, здесь только навигация:

- Бэкенд: composition root в `internal/app`, подпакеты `services`
  (`auth`, `library`, `jobs`, `svcutils`), репозитории —
  [mod-backend](wiki/wiki/pages/mod-backend.md).
- Очереди upload/transcode/extract переведены на общий каркас
  `services/jobs/queue.go`: `Claim → Execute → Finish`, recover паники,
  `RequeueStale`/восстановление после рестарта, `Stop` (при остановке задание
  возвращается в queued), sweep терминальных; доменные ветвления остались в
  конкретных очередях. Тесты — `queue_test.go` и существующие persistence/
  recovery-тесты, `go test ./internal/services/jobs -race` зелёный.
- Миграции переведены на `github.com/pressly/goose/v3` без CLI: Go-версии
  v01…v16 сохранены с номерами и идемпотентностью, SQL-baseline v17 через
  `embed` создаёт текущую схему с нуля, существующие установки помечают его
  применённым без выполнения SQL; `schema_migrations` прежнего формата
  сохранена кастомным `goose.Store` — [dec-sqlite-cgo](wiki/wiki/pages/dec-sqlite-cgo.md).
- Контракт API, авторизация по JWT-кукам и device-code вход —
  [api-surface](wiki/wiki/pages/api-surface.md),
  [api-auth-device](wiki/wiki/pages/api-auth-device.md),
  [flow-device-code-auth](wiki/wiki/pages/flow-device-code-auth.md).
- Пагинация растущих списков (`response.Paginated` + `parsePaged`) и
  UI-пагинация в web и mobile —
  [api-surface](wiki/wiki/pages/api-surface.md),
  [mod-web](wiki/wiki/pages/mod-web.md),
  [mod-mobile](wiki/wiki/pages/mod-mobile.md).
- Превью и обложки: колонки `thumbnail_url`/`cover_url` удалены миграцией
  v16, наличие файла отдают `has_thumbnail`/`has_cover` —
  [mod-backend](wiki/wiki/pages/mod-backend.md).
- Безопасность и статический анализ: write-лимитеры, CORS, проверки путей,
  `golangci-lint`/`govulncheck`/CodeQL/Semgrep/deslop —
  [dec-write-limiter](wiki/wiki/pages/dec-write-limiter.md),
  [dec-static-analysis](wiki/wiki/pages/dec-static-analysis.md).
- Клиенты: web (без offline осознанно —
  [dec-web-no-offline](wiki/wiki/pages/dec-web-no-offline.md)), mobile
  (паритет с удалённым Flutter закрыт), общий слой —
  [mod-web](wiki/wiki/pages/mod-web.md),
  [mod-mobile](wiki/wiki/pages/mod-mobile.md),
  [dec-shared-first](wiki/wiki/pages/dec-shared-first.md).
- Пагинация пикеров mobile: `UploadDestination` (произведения, франшизы)
  и `AddToCollectionSheet` переведены на infinite-хуки и `FlatList` с
  `onEndReached`; коллекции фильтруются по типу после дозагрузки страниц.

## 4. Что осталось (по приоритету)

### 4.1. Device-smoke mobile (Task 25 открыт)

Проверено статически и юнит-тестами, на устройстве — нет: вход (OTP и
QR/device-code) и перезапуск, видео (play/seek/скорость/fullscreen/PiP),
аудио в фоне и на lock screen (artwork из
`mobile/src/player/lockScreenArtwork.ts`), offline (скачивание,
проигрывание, экспорт), загрузка (picker, очередь, прогресс, retry,
уведомление), коллекции, корзина, настройки.

Нужен эмулятор/устройство с доступным backend (`EXPO_PUBLIC_API_BASE`);
APK собирает `make mobile-maestro`.

### 4.2. Maestro-job'ы в CI

`.github/workflows/mobile-e2e.yml` (`maestro-android`, `maestro-android-tv`,
`maestro-ios`) на раннере не запускались. Локально 22 flow зелёные
(18 телефонных на bot34, 4 TV на tv36).

### 4.3. iOS-края

Keychain переживает `clearState`; PiP и background audio требуют
dev/release-сборки (в Expo Go не работают); security-scoped URL при выборе
файлов из «Файлов»; категория audio session.

### 4.4. TV: реальное железо

Android TV покрыт 4 flow только на эмуляторе `tv36`; поведение реального
пульта не подтверждено (раздельные `MEDIA_PLAY`/`MEDIA_PAUSE` в эмуляторе
доходят, одиночная `MEDIA_PLAY_PAUSE` — нет). Fire TV не проверялся.
Web-TV (`?tv=1`) покрыт Playwright, на реальном ТВ-браузере не открывался.

### 4.5. Загрузка в фоне (mobile, вариант B)

Очередь привязана к экрану: уход отменяет пачку. Нужен Android
foreground-service — отдельная задача.

### 4.6. Проверки, которые локально не запускались

`make semgrep` (нет Semgrep), `make codeql` (идёт в CI),
`make backend-vulncheck` (нужна сеть до proxy.golang.org),
Playwright e2e (нужен свободный :8080), Maestro (нужен эмулятор + APK),
ручной kill -9 рестарт очередей после рефакторинга каркаса (сценарий
покрыт persistence/recovery-тестами `upload_queue_persistence_test.go` и
`extract_test.go`, живой процесс не убивался). Перед релизом закрывает CI.

## 5. Как проверять

```bash
(cd backend && go test ./internal/... -count=1)
(cd backend && go test ./internal/services/... -race)
make backend-lint && make deslop
npm run typecheck -w @flux/shared && npm run lint -w @flux/shared && npm run test -w @flux/shared
(cd web && npm run typecheck && npm run lint && npm run test && npm run lint:deadcode)
npm run typecheck -w mobile && npm run lint -w mobile && npm run test -w mobile
(cd mobile && npm run version:sync -- --check)
```

E2E и production build — перед крупными изменениями web. Вики:
`python3 docs/wiki/bin/generate-index.py` после правок страниц.

## 6. Решения, которые нельзя переобсуждать без повода

1. Таблица `metadata` в старых БД остаётся: `DROP TABLE metadata` валит
   вставку в `media` (внешний ключ), закреплено тестом
   `repository/metadata_legacy_test.go`.
2. `thumbnail_url`/`cover_url` удалены (v16); признак — вычисляемые
   `has_thumbnail`/`has_cover`, адрес строит клиент.
3. Двойного кодирования клипов нет: H.264/yuv420p + AAC в MP4,
   классификатор даёт `NormalizeDirect`.
4. `works.title_norm` + уникальный индекс отклонены: одинаковые названия
   легитимны.
5. Фильм в двух сериях фильмов — не баг.
6. `GET /api/trash` — свой конверт, не `Paginated`.
7. `parsePaged` принимает и конверт, и старый массив — не ломать.
8. Очереди jobs используют общий каркас `services/jobs/queue.go`; новую
   очередь/воркер не писать отдельным циклом lifecycle.
9. Миграции — только через goose (`migrations/run.go`); baseline v17 на
   существующих установках (есть таблица `media`) не выполняется, а
   помечается применённым. Down-миграций нет, откат — из бэкапа.

## 7. Грабли окружения

- **Миграции необратимы** — перед апгрейдом сервера копировать `flux.db`.
- **Тесты бэкенда** — из `backend/`, иначе «directory prefix internal».
- **Кеш мобильной сборки не чистить:** `GRADLE_USER_HOME` —
  `mobile/.gradle-home`; запрещены `gradlew clean`,
  `expo prebuild --clean`, временный `GRADLE_USER_HOME`.
- **`frontend/`** в корне — пользовательский каталог, не трогать.
- **Версия backend** — patch в `backend/cmd/server/main.go` при коммите,
  затрагивающем `backend/`.
- **`docs/wiki/wiki/index.md`** gitignored — только генератор, руками не
  править.
- **deslop:** новые находки не подавлять, allow-файлы — только принятый
  долг.
- **E2E для web** требует свободный порт 8080: поднятый backend даёт
  реальные 401 и клиент разлогинивается.
