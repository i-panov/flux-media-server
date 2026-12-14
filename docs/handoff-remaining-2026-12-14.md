# Что осталось — 2026-12-14

Единственный документ с открытыми задачами. Всё остальное в `docs/` —
исторические отчёты и release notes; планы и handoff'ы удалены и заменены
этим файлом (история — в git).

Сделанного здесь нет: только то, что **не сделано**, с файлами, шагами и
критерием приёмки. Порядок — приоритетный.

Версии на момент передачи: backend **1.0.44**, mobile **0.1.54**
(versionCode 72), web **0.1.54**, shared **0.2.0**, HEAD `e2c95fc`.

---

## 1. Общий каркас очередей (единственный крупный долг backend)

**Проблема.** Upload, extract и transcode написаны независимо и повторяют
один цикл: воркер, периодический sweep, восстановление задач после
рестарта, отмена, `Stop`.

Файлы:

- `backend/internal/services/jobs/upload_queue.go`
- `backend/internal/services/jobs/extract.go`
- `backend/internal/services/jobs/transcode_scheduler.go`
- `backend/internal/services/jobs/transcode_worker.go`
- тесты: `upload_queue_test.go`, `extract_test.go`, `transcode_queue_test.go`

**Почему отложено.** Объединение затрагивает восстановление заданий после
рестарта: ошибка = потерянные или задвоенные задачи у пользователя, а
проверяется это только живым процессом.

**Шаги.**

1. Специфицировать контракт: `Claim` → `Execute` → `Finish`, плюс
   `RequeueStale` (что делать с `processing` после падения) и `Stop`
   (дренаж без потери). Без этого шага рефакторинг — переписывание наугад.
2. Вынести каркас в `backend/internal/services/jobs/queue.go`: обобщённый
   по типу задачи, без доменных ветвлений.
3. Перевести очереди по одной, от меньшего риска: `extract` →
   `transcode` → `upload`. После каждой —
   `go test ./internal/services/jobs -race`.
4. После каждого шага — ручная проверка рестарта: поднять сервер, начать
   заливку/нарезку, `kill -9`, поднять снова. Задача должна продолжиться
   или стать ошибкой, но не пропасть и не задвоиться.

**Приёмка:** `-race` зелёный, поведение после рестарта идентично текущему,
в каркасе нет доменных ветвлений.

**Не трогать:** `transcode_plan.go` и `transcode_ffmpeg.go` — это ffmpeg и
классификация, к каркасу отношения не имеют.

---

## 2. Библиотека миграций

**Проблема.** Схема эволюционирует 16 ad-hoc версиями:
`backend/internal/repository/migrations/v01.go` … `v16.go`, каждая через
`runVersion`, версия в `schema_migrations`,
`migrations.LatestVersion = 16`.

**Почему отложено.** Нужен продуктовый выбор (goose / golang-migrate) и
стратегия базовой миграции для уже существующих установок. Ошибка ломает
обновление сервера целиком.

**Шаги.**

1. Выбрать библиотеку: SQL-файлы через `embed`, без обязательного CLI,
   поддержка SQLite. Ориентир — goose.
2. Сделать baseline — одну миграцию, создающую текущую схему целиком.
   Существующие установки получают её как уже применённую (запись в
   `schema_migrations` есть), чистая БД — применяет с нуля.
3. Перенести `v01`…`v16` в формат библиотеки, сохранив номера и
   идемпотентность: хелперы `tableHasColumn`/`dropColumnIfExists` уже есть.
4. Прогнать оба сценария: чистая БД и легаси-БД
   (`repository/metadata_legacy_test.go` — схема с
   `media.metadata_id → metadata`).

**Приёмка:** оба сценария зелёные, `schema_migrations` совместима со
старым форматом. Down-миграций нет и не планируется: откат — из бэкапа.

---

## 3. Device-smoke mobile (Task 25 формально открыт)

Релиз есть, но проверен только статически и юнит-тестами. На железе или
эмуляторе не проверялось:

- вход: OTP-код и QR/device-code, переживание перезапуска приложения;
- видео: play/pause, seek, скорость, fullscreen, PiP;
- аудио в фоне и на экране блокировки, artwork на lock screen
  (`mobile/src/player/lockScreenArtwork.ts` скачивает обложку в кеш и
  отдаёт системе `file://` — на устройстве не проверялось);
- offline: скачивание, проигрывание без сети, экспорт;
- загрузка: picker, очередь, прогресс, retry, системное уведомление;
- коллекции, корзина, настройки, тема.

Нужен эмулятор/устройство с доступным backend (`EXPO_PUBLIC_API_BASE`);
APK собирает `make mobile-maestro`.

---

## 4. Maestro-job'ы в CI не проверялись на раннере

`.github/workflows/mobile-e2e.yml` содержит `maestro-android`,
`maestro-android-tv`, `maestro-ios`. Локально 22 flow зелёные (18
телефонных на bot34, 4 TV на tv36), но **на раннере не запускались**:
возможны правки образа, AVD, KVM и таймаутов.

---

## 5. iOS-края (не проверялись вовсе)

- Keychain переживает `clearState` — сессия может «залипнуть» между
  прогонами e2e;
- PiP и background audio требуют dev/release-сборки, в Expo Go не работают;
- security-scoped URL при выборе файлов из «Файлов» для загрузки;
- категория audio session.

---

## 6. TV: реальное железо

- Android TV покрыт 4 Maestro-flow, но только на эмуляторе `tv36` (AVD из
  `scripts/create-tv-avd.sh`). Поведение реального пульта не подтверждено:
  одиночная `MEDIA_PLAY_PAUSE` в эмуляторе не доходит (MediaSession),
  раздельные `MEDIA_PLAY`/`MEDIA_PAUSE` доходят — на телевизоре может быть
  иначе.
- **Fire TV** не проверялся.
- **Web-TV** (`?tv=1`) покрыт Playwright (`tv-login`, `tv-video`,
  `tv-artist`, `tv-speed`), на реальном ТВ-браузере не открывался.

---

## 7. Загрузка не продолжается в фоне (mobile, вариант B)

Очередь загрузки привязана к экрану: уход с экрана отменяет пачку.
Продолжение в фоне требует Android foreground-service
(`expo-task-manager`/нативный модуль) — отдельная задача, не доработка
текущей.

---

## 8. Мелочь: пагинация пикеров на mobile

`UploadDestination` и `AddToCollectionSheet` берут первую страницу
(`useWorks`, `useFranchises`, `useCollections`). При >50 произведениях
часть списка не видна. Осознанное упрощение — пикер не список для
просмотра. Если браться: те же `*Page`-хуки и `onEndReached`.

---

## 9. Проверки, которые локально не запускались

- `make semgrep` / `make semgrep-deep` — Semgrep не установлен.
- `make codeql` — идёт в CI (`.github/workflows/codeql.yml`).
- `make backend-vulncheck` — нужен доступ к `proxy.golang.org`; локально
  падал на TLS-таймауте, зелёный статус — из CI.
- Playwright e2e (`npm run test:e2e`) — нужен свободный порт 8080.
- Maestro — нужен эмулятор и установленный APK.

Перед релизом эти пункты закрывает CI.

---

## 10. Решения, которые нельзя переобсуждать без повода

1. **Таблица `metadata` в старых БД остаётся.** `DROP TABLE metadata` валит
   `INSERT INTO media` (внешний ключ `media.metadata_id`); закреплено
   `repository/metadata_legacy_test.go`. Безопасная чистка — только
   перестройка `media` без колонки `metadata_id`.
2. **`thumbnail_url`/`cover_url` удалены (v16).** Наличие файла отдают
   вычисляемые `has_thumbnail`/`has_cover`, адрес клиент строит из id.
   Возвращать колонки в модель не нужно.
3. **Двойного кодирования клипов нет:** выход нарезки —
   H.264/yuv420p + AAC в MP4, классификатор даёт `NormalizeDirect`.
4. **`works.title_norm` + уникальный индекс отклонены:** одинаковые
   названия ручного каталога легитимны.
5. **Фильм в двух сериях фильмов** — не баг, кроссоверы разрешены.
6. **`GET /api/trash` — свой конверт** (`collections`, `media`,
   `media_total`, `collections_total`), не `Paginated`.
7. **`parsePaged` принимает и конверт, и старый массив** — не ломать.

---

## 11. Подводные камни

- **Миграции необратимы:** down-путей нет, откат — из бэкапа. Перед
  апгрейдом сервера копировать `flux.db`.
- **Не выполнять `DROP TABLE metadata`** (решение 1).
- **Тесты бэкенда** — из `backend/`: `go test ./internal/... -count=1`;
  подпакеты сервисов — с `-race`.
- **Локальный Go:** `GOTOOLCHAIN=local` и `/usr/local/go/bin` в `PATH`,
  иначе `go` пытается скачать toolchain и падает без сети.
- **Вики:** перед чтением — `python3 docs/wiki/bin/generate-index.py`;
  после правок кода обновлять затронутые страницы (скилл `wiki-update`).
  `docs/wiki/wiki/index.md` gitignored, руками не править.
- **`frontend/`** в корне — пользовательский каталог, не трогать.
- **Кеш мобильной сборки не чистить:** `GRADLE_USER_HOME` — постоянный
  `mobile/.gradle-home`; запрещены `gradlew clean`,
  `expo prebuild --clean`, временный `GRADLE_USER_HOME`.
- **Версия backend** — patch в `backend/cmd/server/main.go` при коммите,
  затрагивающем `backend/`.
- **deslop:** новые находки не подавлять; allow-файлы — только принятый
  долг.
