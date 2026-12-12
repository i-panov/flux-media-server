# Бэкенд-ревью 2026-12-12 — статус и остаток

Ветка: `fix/backend-review-2026-12-12`. Разделы 2, 3 и 4 из первой версии
этого файла закрыты во втором коммите; раздел 1 (клиенты) выполнен в объёме
«совместимость + функции страниц». Ниже — что именно сделано и что осталось.

## Сделано во втором коммите

### Раздел 2. Таблица `metadata` в старых базах
- Модель `models.Metadata`, поля `Media.MetadataID/Metadata`, `MetadataPatch`
  (poster_url/rating/genres), предзагрузки и purge-логика удалены ещё в
  первом коммите.
- Решение «не удалять таблицу в старых базах» закреплено тестом
  `TestLegacyMetadataFKSurvivesWithoutMetadataUsage`: легаси-схема с
  `media.metadata_id REFERENCES metadata(id)` после всех миграций
  продолжает принимать вставки и purge. `DROP TABLE metadata` валит
  `INSERT INTO media`, поэтому таблица остаётся мёртвым балластом.
- На свежих базах таблица не создаётся (`TestAutoMigrate` проверяет
  отсутствие).

### Раздел 3. Отложенная архитектура — решения
- **Двойное кодирование клипов: нет.** Выход нарезки — H.264/yuv420p + AAC
  в MP4; классификатор транскода определяет его как `NormalizeDirect`
  (файл берётся как есть). Закреплено тестом
  `TestClassifyClipOutputIsDirectWithoutReencode`.
- **Колонки `thumbnail_url`/`cover_url` решено оставить.** Значение —
  производное от id, но пустая строка кодирует «превью ещё нет»; если
  вычислять URL безусловно, клиент начнёт грузить картинки, которых нет.
  Чтобы убрать колонки, нужен способ отличать отсутствие превью без
  стоимости запроса на каждую строку (например, `has_thumb` из
  thumbnail_tasks) — отдельная задача.
- **Каркас очередей upload/extract/transcode, разбиение `services`,
  библиотека миграций** — по-прежнему отложены: высокий регрессионный риск
  (очереди), unexported-связи пакета, продуктовый выбор библиотеки. Текущее
  состояние проверено тестами; менять без отдельного цикла не стоит.

### Раздел 4. Хвосты
- Вики обновлена: `api-surface` (133 маршрута, файлы пакета app, CORS PATCH,
  `newLimiter`, пагинация), `mod-backend` (структура пакета, Shutdown,
  `recoverPanic`, `runVersion`), `dec-sqlite-cgo` (`busy_timeout=15000`,
  `LatestVersion`), `dec-content-path-v14` (расположение `RunV14`),
  `api-auth-device` (routes.go, чистка device_auths), `flow-device-code-auth`
  (routes.go), `overview` (HMAC-SHA256 вместо SHA-256). Оглавление
  перегенерировано.
- `AGENTS.md`: `busy_timeout` исправлен на 15000.
- Пустые каталоги от тестов (`backend/internal/app/{data,Movies,TV}`,
  `handlers/data`) остаются: тесты собирают Config без `Storage`, а `New`
  подставляет относительные дефолты. Косметика, не влияет на код.
- Semgrep локально не запускался (не установлен); CodeQL/govulncheck — CI.

### Раздел 1. Клиенты и пагинация
- В `packages/shared/src/api/pagination.ts` добавлены `Paged<T>`,
  `parsePaged` (принимает и конверт, и голый массив старых серверов) и
  `pageQuery`.
- Функции `fetchCollections`, `fetchCollectionItems`, `fetchWorks`,
  `fetchFranchises`, `fetchImportJobs`, `listOriginals`, `listTranscodes`
  теперь разворачивают конверт и по-прежнему возвращают массив — все
  существующие экраны web/mobile работают без правок.
- Добавлены постраничные варианты для будущей пагинации UI:
  `fetchCollectionsPage`, `fetchCollectionItemsPage`, `fetchWorksPage`,
  `fetchFranchisesPage`, `fetchImportJobsPage`, `listOriginalsPage`,
  `listTranscodesPage` — возвращают `{items,total,limit,offset}`.
- `web/src/api/transcode.ts` принимает оба формата.
- Проверено: shared typecheck/lint/biome/183 теста, web typecheck и 19
  тестов API, mobile typecheck и 383 теста.

## Сделано после второго коммита (третий этап, master)

- **HTTP-тесты тегов и клипов:** `handlers/tags_test.go` (список, фильтр по
  группе, CRUD, 409 на дубль слага, bulk, теги сущностей, 400 для картинок)
  и `handlers/clip_test.go` (валидация диапазона/типа, 404, отмена
  завершённой задачи, постраничный список).
- **Проверки путей унифицированы:** общее ядро `ResolveWithinRoots`
  (pathutil); `StreamerService` и `ResolveAllowedFile` используют его,
  различие — флаг `requireExisting` (стример допускает ещё не созданный файл).
- **Загрузка/установка тегов унифицирована:** `attachTagsToMediaRows`
  использует общий `loadTagLinks`; `Set{Media,Work,Franchise}Tags` — общий
  `replaceTags` с валидацией групп.
- **Пакет `services` разбит:** `auth`, `library`, `jobs`, `svcutils`;
  корневой `services` — фасад с алиасами. Все 13 пакетов тестов зелёные
  (`-race` для подпакетов), golangci-lint 0, deslop ok (allow-файл
  перепривязан к новым путям).

## Что осталось (следующий этап)

1. **UI-пагинация в web/mobile** для списков, которые теперь отдают
   страницы: корзина, коллекции, элементы коллекции (сезоны длиннее 50
   серий), произведения, франшизы, артисты, клипы, импорт, админские
   originals/transcodes. Постраничные функции уже есть; экраны пока
   показывают первую страницу (у клипов/импорта раньше было 30 последних —
   поведение не ухудшилось, но остальные записи теперь доступны только
   через `*Page`).
2. **Решение по `thumbnail_url`/`cover_url`** (см. выше): нужен признак
   наличия превью, чтобы убрать хранимые производные значения.
3. **Отложенная архитектура**: общий каркас очередей и библиотека миграций
   — требуют отдельного цикла с регрессионным прогоном. Разбиение `services`
   выполнено.
4. **Мелочи**: пустые каталоги от тестов; Semgrep/CodeQL — по CI.
5. **Предсуществующие предупреждения web-lint** (не связаны с правками):
   `VideoDetailPage.tsx` — unused eslint-disable, `useVideoRate.ts` —
   missing dependency `videoRef`.

## Проверки второго коммита

- Backend: `go test ./internal/...` — 11 пакетов зелёные, включая новые
  тесты легаси-metadata и direct-классификации клипа.
- Вики: `generate-index.py` выполнен.
- JS: см. раздел 1 (shared/web/mobile).
