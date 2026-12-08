# Phase 5 (Hygiene, Splits, CI, E2E) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Закрыть P3-гигиену, распилить god-файлы, допокрыть тестами критичные пути, включить архитектурный линтер в CI, решить вопрос с Semgrep, добавить Docker-smoke и E2E-харнес mobile через `android_*`.

**Architecture:** Порядок — P3 пакетом (5.1–5.3) → распил god-файлов по одному PR на файл (5.4–5.8, каждый с зелёным CI) → тесты (5.9–5.11) → CI/инфра (5.12–5.15) → E2E-харнес (5.16) → ворота+мерж (5.17). Поведение не меняется нигде, кроме осознанного CORS-дефолта (5.3).

**Tech Stack:** Go 1.27 (Fiber, GORM), TypeScript (web/vitest, mobile/vitest), Playwright, `android_*`-харнес, Docker compose, GitHub Actions (ci.yml: backend/web/shared-mobile/docker).

---

## File Structure

- Modify: `backend/internal/handlers/{catalog,tags,trash,collection}.go` — унификация 404/500 через `repoError`.
- Modify: `backend/internal/services/media_loader.go` (`safeLoaderFilename` → обёртка над `SanitizeFilename`), `backend/internal/services/media_loader_test.go` (обновить ожидания), `backend/internal/services/pathutil.go` (без изменений — канон).
- Modify: `web/src/features/upload/useUploadQueue.ts` (`invalidateList` расширить), `web/src/features/video/VideoPage.tsx` (стрелки клавиатуры; затем распил), `web/src/features/catalog/admin/WorkAdminPanel.tsx` (распил), `web/README.md` (если тронет стили — нет).
- Modify: `backend/internal/app/app.go` (CORS-дефолт: не регистрировать middleware при пустом `CORSOrigins`; распил `New`), `backend/internal/app/app_test.go`, `backend/configs/config.example.yaml`.
- Modify: `mobile/src/api/upload.ts` (MIME-таблицы — только тест-контракт, код не менять без нужды), `mobile/src/api/upload.test.ts` (контракт-таблица).
- Create: `backend/internal/repository/migrations/*.go` (новый пакет), ужать `db.go`.
- Create: `backend/internal/services/transcode_{scheduler,worker}.go` (переезд без смены логики).
- Create: `web/src/features/video/Video{Toolbar,Tabs,Grid}.tsx`; разбить `WorkAdminPanel.tsx` по секциям.
- Create: `backend/internal/middleware/security_test.go`, `admin_test.go`; расширить `handlers/{download,sendfile}-тесты` (или новый `streaming_test.go`); `services/transcode_ffmpeg_test.go` (fake `FFmpegRunner`).
- Modify: `.github/workflows/ci.yml` (job `deslop`); `docs/` — решение по Semgrep; `scripts/docker-smoke.sh` (новый) + расширение docker-job при необходимости; `.github/workflows/mobile-e2e.yml` (deprecated-шапка).
- Create: `docs/mobile-e2e-android.md` (чек-лист харнеса) + артефакты прогона.
- Modify: `docs/plans/2026-12-07-phase-5-hygiene.md` (этот файл) — только фиксами по ходу.

---

### Task 5.0: Baseline (S)

- [ ] **Step 1:** Зафиксировать: `wc -l` топ-файлов (db.go 1440, app.go 1410, transcode_queue.go 1348, scanner.go 1064, auth.go 1023, upload_queue.go 1017, VideoPage.tsx ~470, WorkAdminPanel.tsx 468, mobile catalog-admin 789 — mobile НЕ трогаем, это роут), число тестовых файлов backend/web/mobile/shared, `git status` чист, ветка `feat/phase-5-hygiene` от master.

### Task 5.1: Единый `repoError` (S)

Контекст: `helpers.go:27 repoError(c, err, notFoundMsg, serverMsg)` — 404 на `RecordNotFound`, иначе лог + 500. Локальные `mapError` в `catalog.go:479`/`tags.go:33`, `mapTrashError` (`trash.go:306`), `mapParentError` (`collection.go:176`) содержат доменные 400/409-ветки — их НЕ удалять.

- [ ] **Step 1: Аудит.** Прочитать 4 маппера целиком. Для каждого: (а) есть ли ветка `RecordNotFound → 404` — если нет, добавить ПЕРЕД default; (б) default-ветка — заменить тело на логирование + 500 через `repoError`-семантику (либо прямой вызов `repoError`, если сообщения подходят, либо оставить свой текст но с тем же `log.Printf` + 500).
- [ ] **Step 2: Verify.** `cd backend && go test ./internal/handlers/ -count=1` PASS (404/500-кейсы покрыты существующими тестами).
- [ ] **Step 3: Commit.** `git add backend/internal/handlers/catalog.go backend/internal/handlers/tags.go backend/internal/handlers/trash.go backend/internal/handlers/collection.go && git commit -m "refactor(backend): 404/500 через единый repoError-путь"`

### Task 5.2: `safeLoaderFilename` → обёртка над `SanitizeFilename` (S)

- [ ] **Step 1: Implement.** Заменить тело `safeLoaderFilename` (`media_loader.go:670-677`) на:
```go
func safeLoaderFilename(name string) string {
	// Имена из ответа loader'а недоверенные: сначала грубая чистка,
	// затем строгая валидация канона. Невалидное → "" → вызывающий
	// подставит "download-<jobID>".
	cleaned := strings.Trim(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"), ". ")
	if cleaned == "" {
		return ""
	}
	base, err := SanitizeFilename(cleaned)
	if err != nil {
		return ""
	}
	return base
}
```
Импорты `strings` уже есть; `SanitizeFilename` — тот же пакет (`pathutil.go`), импорт не нужен.
- [ ] **Step 2: Update tests.** `TestSafeLoaderFilename` (`media_loader_test.go`): обновить ожидания под строгое поведение — пути с сепараторами (`../../video.mp4` → теперь `""`, раньше `"video.mp4"`), control-chars/не-UTF8 → `""`. Это осознанное ужесточение: имена из путей больше не выводятся.
- [ ] **Step 3: Verify.** `cd backend && go test ./internal/services/ -run 'TestSafeLoaderFilename|TestMediaLoader' -count=1` PASS.
- [ ] **Step 4: Commit.** `git add backend/internal/services/media_loader.go backend/internal/services/media_loader_test.go && git commit -m "refactor(backend): safeLoaderFilename как обёртка SanitizeFilename"`

### Task 5.3: CORS-дефолт same-origin (S)

Критично: fiber подменяет пустой `AllowOrigins` на `"*"` (`cors.go:101-103` в v2.52.16) — просто убрать наш фолбэк `"*"` НЕЛЬЗЯ, эффекта не будет. Правильно — не регистрировать middleware вообще.

- [ ] **Step 1: Implement.** В `app.go` (~строки 669-678) заменить:
```go
	allowOrigins := cfg.Server.CORSOrigins
	if allowOrigins == "" {
		allowOrigins = "*"
	}
	fiberApp.Use(cors.New(cors.Config{...}))
```
на:
```go
	// Пустой CORSOrigins = same-origin only: middleware не регистрируем
	// вообще (fiber подменил бы пустое значение на "*"). Same-origin
	// запросам CORS-заголовки не нужны.
	if cfg.Server.CORSOrigins != "" {
		allowOrigins := cfg.Server.CORSOrigins
		fiberApp.Use(cors.New(cors.Config{
			AllowOrigins:     allowOrigins,
			AllowMethods:     "GET, POST, PUT, DELETE, OPTIONS",
			AllowHeaders:     "Origin, Content-Type, Accept, Authorization",
			AllowCredentials: allowOrigins != "*",
		}))
	}
```
В `config.example.yaml`: `"*"` → `""` + комментарий «пусто = same-origin only; укажите origin'ы через запятую при необходимости».
- [ ] **Step 2: Test.** Проверить существующие CORS-тесты (`grep -rn "CORS\|Origin" backend/internal/app/app_test.go` — зеркалить паттерн): кейс «без конфига → нет заголовка `Access-Control-Allow-Origin` на кросс-доменном запросе» + «с конфигом → заголовок есть». Прогон пакета.
- [ ] **Step 3: Verify.** `cd backend && go test ./internal/app/ ./internal/config/ -count=1`.
- [ ] **Step 4: Commit.** `git add backend/internal/app/app.go backend/internal/app/app_test.go backend/configs/config.example.yaml && git commit -m "feat(security)!: CORS-дефолт same-origin (без middleware при пустом конфиге)"`

### Task 5.4: Инвалидации после upload (S)

- [ ] **Step 1: Implement.** `invalidateList` (`useUploadQueue.ts:240-242`) расширить до паритета с `useDeleteMedia` (`web/src/api/media.ts:78-85`, 7 ключей минус `trash` — удалённого нет, созданное есть):
```ts
const invalidateList = (uploadType: UploadType) => {
	void queryClient.invalidateQueries({ queryKey: ["media", uploadType] });
	void queryClient.invalidateQueries({ queryKey: ["collections"] });
	void queryClient.invalidateQueries({ queryKey: ["favorites"] });
	void queryClient.invalidateQueries({ queryKey: ["progress"] });
};
```
Целевые `works`/`franchises` уже инвалидируются в `addToTarget` — не дублировать (проверить чтением 244+).
- [ ] **Step 2: Test.** Расширить существующий тест очереди (найти по `invalidateList` в `useUploadQueue*.test.*`; если файла нет — кейс в ближайший тест очереди по паттерну соседних): после `done` — `queryClient.getQueryCache()` не содержит свежих `["collections"]`/`["favorites"]`/`["progress"]` (инвалидированы).
- [ ] **Step 3: Verify.** `cd web && npx vitest run src/features/upload && npm run typecheck`.
- [ ] **Step 4: Commit.** `git add web/src/features/upload/useUploadQueue.ts <тест> && git commit -m "fix(web): инвалидации коллекций/избранного/прогресса после заливки"`

### Task 5.5: Стрелки в табах VideoPage (S)

Факт: `role="tablist"` + `aria-label` УЖЕ есть (`VideoPage.tsx:156-157`) — от ревью осталась только клавиатура. Ручная активация (как spatial-навигация TV): стрелки двигают фокус, выбор — по Enter/клику.

- [ ] **Step 1: Implement.** В `VideoTabButton` добавить:
```tsx
onKeyDown={(event) => {
	if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
	event.preventDefault();
	const order: VideoTab[] = ["videos", "films", "series", "film_series", "franchises"];
	const index = order.indexOf(value);
	const target = event.key === "ArrowRight" ? order[index + 1] : order[index - 1];
	if (target === undefined) return;
	void setFocus(`video-tab-${target}`);
}}
```
(`setFocus`, `value` уже в скоупе — `setFocus` используется в `onDown` выше; `VideoTab` тип уже импортирован.)
- [ ] **Step 2: Test.** `grep -rn "tab" web/e2e/library.spec.ts web/e2e/tv-video.spec.ts | head` — найти покрывающий табы спек; добавить кейс: фокус на табе + `ArrowRight` → фокус ушёл на следующий таб, `aria-selected` не сменился до Enter. Если таба-кейсов нет нигде — зафиксировать ручную проверку (Tab → стрелки → Enter) в отчёте вместо автотеста, без выдумывания инфраструктуры.
- [ ] **Step 3: Verify.** `cd web && npm run typecheck && npx vitest run src/features/video` (+ e2e-кейс если добавлен).
- [ ] **Step 4: Commit.** `git add web/src/features/video/VideoPage.tsx <e2e?> && git commit -m "a11y(web): стрелки в табах видео (ручная активация)"`

### Task 5.6: MIME-контракт mobile↔backend (S)

Код НЕ менять (таблицы рабочие, тест `upload.test.ts` есть). Только контракт-тест против дрейфа.

- [ ] **Step 1: Test.** В `mobile/src/api/upload.test.ts` добавить таблицу — дословный список backend (`scanner.go:36-53`: video 9 шт, audio 9 шт, image 6 шт — сверить чтением файла, скопировать точно) с комментарием `// Синхронизировать со scanner.go videoExtensions/audioExtensions/imageExtensions (2026-12-08)` и ассёртом: каждое расширение из backend-списка присутствует в `MEDIA_TYPE_BY_EXTENSION` с верным типом; плюс обратное — каждое расширение mobile-таблицы есть в backend-списке.
- [ ] **Step 2: Verify.** `npm run test -w mobile` (целевой файл) PASS.
- [ ] **Step 3: Commit.** `git add mobile/src/api/upload.test.ts && git commit -m "test(mobile): MIME-таблица в паритете со scanner.go"`
- [ ] `SERVER_URL_KEY` в SecureStore — осознанно как есть, без действий (зафиксировать в журнале релиза).

### Task 5.7: Распил `App.New` (M)

- [ ] **Step 1: Инвентаризация.** Прочитать `App.New` целиком (`app.go:231-1185`), выписать секции: init middleware / init repositories / init limiters / register routes / start background (по факту кода, не по памяти).
- [ ] **Step 2: Split.** Вынести `registerRoutes()`, `initLimiters()`, `startBackground()` (+ при необходимости `initMiddleware`) как методы/функции БЕЗ смены поведения и порядка регистрации. Лимитеры Фазы 3 уже выделены — учесть.
- [ ] **Step 3: Verify.** `go build ./...`, `go test ./internal/... -count=1`, `golangci-lint run ./internal/app/` (порог строк — сверить с `.deslop-allow.go`), smoke-запуск сервера + 1 upload + 1 стрим.
- [ ] **Step 4: Commit.** Отдельный PR-коммит только по этому файлу.

### Task 5.8: `db.go → repository/migrations/` (M)

- [ ] **Step 1: Move.** Новый пакет `backend/internal/repository/migrations/`: перенести `runMigrationsV1–V14` + хелперы (`makeStoredPathsAbsolute`, `resolveLegacyPath`, `pathIsFile`, `dedupeMetadataExternal*` — инвентаризовать grep'ом все `runMigrations*` и их зависимости). В `db.go` остаются `InitDB`/`AutoMigrate`/триггеры/индексы/сиды/`guardLegacyCatalogSchema` + тонкий диспетчер по версиям.
- [ ] **Step 2: Verify.** Миграционные тесты с нуля и поверх старой БД (путь v13→v14!): `go test ./internal/repository/ -race`. Diff-проверка списка применяемых версий до/после (лог `schema_migrations` на фикстуре).
- [ ] **Step 3: Commit.** Отдельный коммит.

### Task 5.9: Распил `transcode_queue.go` (M)

- [ ] **Step 1: Split.** `services/transcode_queue.go` (1348 строк): очередь/планировщик (`New/Enqueue/Get/Cancel/Retry/RequeueInterrupted/Stop/wakeWorker/worker/claimNext` + типы) → `transcode_scheduler.go`; исполнение (`safeProcess/process` ~330 строк) → `transcode_worker.go`. `transcode_plan.go`/`transcode_ffmpeg.go` уже отдельные — не трогать. Без смены логики.
- [ ] **Step 2: Verify.** Существующие 1062 строки тестов зелёные без правок (или с минимальными переименованиями импортов — их нет, пакет тот же).
- [ ] **Step 3: Commit.** Отдельный коммит.

### Task 5.10: Распил `VideoPage` (M)

- [ ] **Step 1: Split.** `VideoPage.tsx` (~470): `VideoToolbar` (поиск/сорт/фильтры + табы `VideoTabs`), `VideoGrid` (сетка + «загрузить ещё»), страница — композиция + `ContinueWatching`/`FavoriteSection`/`CollectionsSection`. Пропсы типизировать, поведение 1:1.
- [ ] **Step 2: Verify.** `typecheck+lint+test` web; Playwright video-flow; визуальный чек ключевых экранов (скриншоты до/после при сомнениях).
- [ ] **Step 3: Commit.** Отдельный коммит.

### Task 5.11: Распил `WorkAdminPanel` = catalog-admin (M)

- [ ] **Step 1: Спайк (≤0.5 дня).** Файл `web/src/features/catalog/admin/WorkAdminPanel.tsx` (468 строк, один экспорт) — инвентаризовать секции return'а (grep JSX-блоков), подтвердить что это и есть «catalog-admin» из ревью (других кандидатов grep не нашёл).
- [ ] **Step 2: Split.** Разбить по секциям на подкомпоненты в том же каталоге. Без смены поведения.
- [ ] **Step 3: Verify + commit** как 5.10.

### Task 5.12: Тесты middleware (M)

- [ ] **Step 1: `security_test.go`.** Новый `backend/internal/middleware/security_test.go` (зеркалить паттерн `auth_test.go` того же пакета — открыть и скопировать конструкт тестового Fiber-приложения): CSP/HSTS/frame-ancestors заголовки; HSTS только на https / X-Forwarded-Proto за доверенным peer; на http — нет.
- [ ] **Step 2: `admin_test.go`.** Не-админ → 403, без сессии → 401, админ → next, ошибка БД → 500 (мок `UserRepository` — посмотреть как мокают репозитории в `handlers/*_test.go`, повторить приём).
- [ ] **Step 3: Verify + commit.** `go test ./internal/middleware/ -count=1` PASS.

### Task 5.13: Тесты стриминга (M)

- [ ] **Step 1: Прочитать.** `handlers/sendfile.go`, `media.go` SendFile-путь, `streamer.go` ResolveStreamPath, существующий `thumb_test.go` как образец.
- [ ] **Step 2: Тесты.** Новый `handlers/streaming_test.go` (или расширить thumb_test — по месту): 404 без утечки пути ФС в теле/заголовках; range-запрос (206 + Content-Range); отсутствующий файл → JSON-ошибка, а не текст fasthttp; обычный 200 со стабильными заголовками.
- [ ] **Step 3: Verify + commit.** Пакет handlers PASS.

### Task 5.14: Тесты `transcode_ffmpeg` (M)

- [ ] **Step 1: Проверить точку внедрения.** `grep -n "FFmpegRunner" backend/internal/services/transcode*.go backend/internal/app/app.go | head` — если конструктор очереди/сервиса принимает интерфейс `FFmpegRunner` (`transcode_ffmpeg.go:15` — «Интерфейс ради тестов») — писать fake (`Probe` возвращает фикс. длительность, `TranscodeVideo` пишет входные args в слайс + создаёт пустой dst-файл, `progress`-колбэк дёрнуть парой апдейтов).
- [ ] **Step 2: Тесты.** Enqueue → worker вызывает `TranscodeVideo` с планом из `transcode_plan_test`-логики; `transcodeTimeout` граничные (0, отрицательная, огромная длительность + cap); отмена контекста убивает процесс (fake: заметил cancel — вернул ctx.Err).
- [ ] **Step 3: Verify + commit.** Пакет services PASS. Если конструктор НЕ принимает интерфейс (жёсткий `SystemFFmpegRunner`) — NEEDS_CONTEXT, дальше не идти (нужен рефакторинг внедрения, вне скоупа).

### Task 5.15: `deslop` в CI (S)

- [ ] **Step 1.** Открыть `.github/workflows/ci.yml`, скопировать окружение backend-job'а (Go setup) и shared-mobile-job'а (node). Добавить job `deslop` (или степы в существующие): `make deslop` (TS: `$(DESLOP) --lang typescript --allow .deslop-allow.ts`; Go: `cd backend && $(DESLOP) --lang go --allow ../.deslop-allow.go`). `DESLOP` — проверить как резолвится в Makefile (бинарь/докер?) и доступен ли в раннере; если нужен локальный бинарь — задокументировать установку рядом с `backend-lint-install`.
- [ ] **Step 2: Verify.** Зелёный CI на PR с заведомо чистым кодом; проверка что новый god-файл фейлит job (отрицательный контроль — можно локально подсунуть копию).
- [ ] **Step 3: Commit.** `git add .github/workflows/ci.yml && git commit -m "ci: deslop в пайплайн"`

### Task 5.16: Решение по Semgrep + Docker smoke + mobile-e2e deprecated (M)

- [ ] **Step 1: Semgrep.** Попробовать полные наборы локально (аналог `make semgrep-deep`); если зелёно и быстро (<5 мин) — расширить `.semgrep/rules` или добавить job; иначе — задокументировать решение «2 локальных правила + CodeQL extended достаточно» в `docs/` (куда — рядом с security-докой, `SECURITY.md` или `docs/` индекс).
- [ ] **Step 2: Docker smoke.** Проверить что делает существующий docker-job в ci.yml (`grep -n -A15 "^  docker:" .github/workflows/ci.yml`); если там только build — добавить/расширить скриптом `scripts/docker-smoke.sh`: сборка → старт → `/api/health` (версия!) → 1 upload (debug OTP) → 1 стрим → стоп. Порты: host `${HOST_PORT:-8095}` → контейнер 8080.
- [ ] **Step 3: mobile-e2e deprecated.** В шапку `.github/workflows/mobile-e2e.yml` дописать: DEPRECATED, ссылка на E2E-харнес Фазы 5 (docs/mobile-e2e-android.md, шаг 5.17). Сам workflow не удалять, `.maestro/`-flow оставить как reference.
- [ ] **Step 4: Commit.** По одному коммиту на шаг (semgrep-решение / docker-smoke / deprecated).

### Task 5.17: E2E-харнес через `android_*` (M)

Maestro НЕ использовать (решение спека). Эмулятор `emulator-5556` + инструменты `android_device`/`android_app`/`android_ui`/`android_input`/`android_screenshot`/`android_log`.

- [ ] **Step 1: Подготовка.** Backend master + тестовый конфиг (debug OTP), засеять медиа: `ls backend/data` — если пусто, залить 1–2 мелких файла через API upload (сгенерировать крошечный mp4/png локально; ffmpeg может отсутствовать — тогда jpg как мем + пустые состояния списков как валидные чек-поинты).
- [ ] **Step 2: Харнес.** Создать `docs/mobile-e2e-android.md` — чек-лист: старт приложения (`android_app start`) → табы видны (`android_ui`) → поиск+сортировка → плеер play/pause/seek → upload с прогрессом → `android_log` без крашей. Каждый пункт: команда + ожидаемое + скриншот (`android_screenshot`).
- [ ] **Step 3: Прогон.** Выполнить чек-лист на emulator-5556 против backend master. Артефакты — скриншоты + лог. Любой краш = блокер релиза Фазы 5.
- [ ] **Step 4: Commit.** `git add docs/mobile-e2e-android.md && git commit -m "docs: E2E-харнес mobile через android_* + отчёт прогона"`

### Task 5.18: Ворота Фазы 5 + мерж + вики (S)

- [ ] Полные ворота: `go test ./internal/...`, `golangci-lint`, `semgrep` (локальные), web `typecheck+lint+test+lint:deadcode+size`, shared, mobile (typecheck/lint/test + `version:sync --check`), `expo config --type introspect`.
- [ ] Метрики: сравнить топ-файлов с baseline 5.0 (должны ужаться), CSS в бюджете/лимите.
- [ ] Мерж ветки в master одним merge-коммитом; вики-апдейт затронутых страниц (минимум — проверить `mod-backend`/`mod-web`/линт-страницы на противоречия) + `Wiki-Op: update` + regen индекса.

## Self-Review (выполняется автором плана после написания)

1. **Spec coverage:** P3 (5.1–5.6: repoError, safeLoaderFilename, CORS, инвалидации, табы-клавиатура, MIME-контракт) + распил (5.7–5.11) + тесты (5.12–5.14) + CI/инфра (5.15–5.16) + харнес (5.17) + ворота (5.18). SERVER_URL_KEY — осознанно без действий.
2. **Placeholder scan:** нет TBD/TODO; каждый шаг — с кодом или точной командой grep/файлом-строкой; места с ветвлением («если X — то Y») имеют оба исхода.
3. **Type consistency:** новых кросс-файловых сигнатур почти нет (middleware, хелперы тестов); breaking changes запрещены (CORS-дефолт — documented behavior change конфига, не API).
4. **Честные оговорки:** fiber подменяет пустой AllowOrigins на "*" (проверено в исходниках v2.52.16) — отсюда skip-middleware; tablist уже существует — остался только keyboard-навигация; VTT-парсер вне скоупа; `size` может висеть (обход через dist).
