# Phase 4 (Breaking Envelope) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Единый конверт успешных JSON-ответов API `{data: ...}` вместо голых тел: backend отдаёт через `response.OK`, shared `apiFetch` разворачивает прозрачно для клиентов, один скоординированный релиз backend+shared+web+mobile.

**Architecture:** Одна короткая ветка, заморозка API (никаких изменений контрактов вне ветки), порядок мержа строго backend → shared → клиенты, общий e2e-прогон как ворота. Промежуточной совместимости нет (решение A спека). Ошибки (`response.Error`) не трогаем. Бинарные/файловые ответы (`SendFile`/`Send`: стримы, превью, обложки, PWA-ассеты) и `text/vtt` (`ServeSub`) не JSON — не трогаем. 204 без тела — как было.

**Tech Stack:** Go 1.27 (Fiber), TypeScript, shared `@flux/shared` (minor-бамп: ломающее изменение транспорта), Playwright + `android_*`-харнес.

---

## File Structure

- Modify: `backend/internal/response/response.go` — `OK(c, data)` + тип `SuccessResponse`.
- Modify: ~109 точек в 16+ файлах `backend/internal/handlers/` (`upload, progress, auth, metadata, thumb, transcode, import, maintenance, artist, tags, media, extract, collection, favorite, admin, trash` + `download, clip, subs, sendfile?, web?` — см. инвентаризацию; `web.go`/`sendfile.go`/`thumb.go`/`media.go SendFile` — НЕ трогать).
- Test: `backend/internal/handlers/*_test.go` — ассёрты тел с учётом конверта.
- Modify: `packages/shared/src/api/client.ts` — разворот конверта в JSON-парсинге (`parseJSON` + точки, где тело уже распарсено).
- Test: `packages/shared/src/api/client.test.ts` — кейсы конверта.
- Modify: `packages/shared/package.json` (`0.1.x` → `0.2.0`, minor), `web/package.json`, `mobile/package.json` (`@flux/shared` → `0.2.0`) + `package-lock.json`.
- Check-only (ожидается без изменений кода): `web/src/api/*`, `mobile/src/api/*` (идут через `apiFetch` — прозрачно), `web/e2e/**`, `backend/e2e/real/run.sh` (обновить ассёрты тел при наличии).

---

### Task 4.0: Инвентаризация и ветка (S)

- [ ] **Step 1: Точный инвентарь.** Из корня:
```bash
grep -rn "fiber.Map{" backend/internal/handlers --include="*.go" | grep -v "_test" | wc -l   # baseline: 52
grep -rn "c\.JSON(" backend/internal/handlers --include="*.go" | grep -v "_test" | grep -v "fiber.Map{" | wc -l   # baseline: 57
grep -rn "c\.SendFile\|c\.Send(\|c\.Download\|SendStream" backend/internal/handlers --include="*.go" | grep -v "_test" | wc -l   # НЕ трогать
grep -rn '"data"' backend/internal/handlers --include="*.go" | grep -v "_test" | head   # коллизий ключа data быть не должно
```
Если `grep '"data"'` находит голые ответы с собственным полем `data` — STOP, NEEDS_CONTEXT (правило разворота станет неоднозначным, нужен другой маркер).

- [ ] **Step 2: Ветка.** `git checkout -b feat/phase-4-envelope` от master. Заморозка API: в эту ветку — только конверт, никаких других изменений контрактов.

---

### Task 4.1: Backend — `response.OK` + замена (M)

- [ ] **Step 1: Write the helper + failing test.** В `backend/internal/response/response.go` добавить:
```go
// SuccessResponse — единый конверт успешных JSON-ответов API.
// Клиенты разворачивают data через shared apiFetch и валидируют
// внутренность своими zod-схемами без изменений.
type SuccessResponse struct {
	Data interface{} `json:"data"`
}

// OK sends a JSON success response wrapped in the standard envelope.
func OK(c *fiber.Ctx, data interface{}) error {
	return c.JSON(SuccessResponse{Data: data})
}
```
Тест в `backend/internal/response/response_test.go` (зеркалить соседние тесты файла): `OK` с map/struct/slice → тело `{"data":...}` ровно, статус 200. Прогон `cd backend && go test ./internal/response/ -count=1` — FAIL (нет `OK`).

- [ ] **Step 2: Implement helper.** Код шага 1. Прогон — PASS.

- [ ] **Step 3: Replace all success bodies.** Во всех местах из инвентаризации шага 4.0:
  - `return c.JSON(fiber.Map{...})` → построить значение и `return response.OK(c, value)`. Где Map собирается инлайн — вынести в переменную `payload := fiber.Map{...}` (или struct/map как было) и отдать в `OK`. Импорт `fiber` остаётся там, где `fiber.Map`/`fiber.Ctx` ещё используются.
  - `return c.JSON(x)` (модели, слайсы, `transcodeStatusResponse(...)`, `payload`, `resp`, `result`, `jobs`, `Status()`, списки) → `return response.OK(c, x)`.
  - НЕ трогать: `c.SendFile`/`c.Send` (бинарные/ассеты), `ServeSub` (text/vtt — не `c.JSON`), `response.Error`, 204-пути (нет тела).
  - Проверить импорт `response` в каждом тронутом файле (`"flux/internal/response"`; в большинстве уже есть из-за `response.Error`).
  - `Paginated` (`response.go`): оставить как есть — он отдаёт голый `{items,...}` через `c.JSON(fiber.Map...)`. РЕШЕНИЕ ПО ПЛАНУ: обернуть и его — заменить тело на `return OK(c, fiber.Map{"items": items, "total": total, "limit": limit, "offset": offset})`. Клиентские схемы пагинации не меняются (разворот в shared).
  - `GET /api/health`: обернуть как все (`OK(c, fiber.Map{"status":..., "version":...})` — проверить текущую форму ответа health в коде; docker-healthcheck — spider по статусу, прозрачно).

- [ ] **Step 4: Update backend tests.** Прогнать `cd backend && go test ./internal/handlers/ -count=1`; каждый упавший ассёрт тела обновить: ожидаемый JSON заворачивается в `{"data": ...}` (http-тесты обычно сравнивают распарсенный map — добавить уровень `data`). Прогонять пакетами до полного `go test ./internal/... -count=1` PASS.

- [ ] **Step 5: Commit.**
```bash
git add backend/internal/response/response.go backend/internal/response/response_test.go backend/internal/handlers/
git commit -m "feat(api)!: единый конверт успешных ответов {data}"
```

---

### Task 4.2: Shared — разворот конверта (S)

- [ ] **Step 1: Write the failing test.** В `packages/shared/src/api/client.test.ts`, в `describe("apiFetch")` добавить:
```ts
	it("разворачивает конверт {data}", async () => {
		vi.stubGlobal(
			"fetch",
			vi.fn().mockResolvedValue(jsonResponse({ data: { ok: true } })),
		);
		await expect(apiFetch("/x")).resolves.toEqual({ ok: true });
	});

	it("отдаёт как есть тело без конверта", async () => {
		vi.stubGlobal(
			"fetch",
			vi.fn().mockResolvedValue(jsonResponse([1, 2, 3])),
		);
		await expect(apiFetch("/x")).resolves.toEqual([1, 2, 3]);
	});
```
(`jsonResponse` уже есть в файле.) Прогон `cd packages/shared && npx vitest run src/api/client.test.ts` — FAIL (первый кейс вернёт `{data:{ok:true}}` целиком).

- [ ] **Step 2: Implement.** В `packages/shared/src/api/client.ts`, в `parseJSON` (строки ~118–135) после успешного `JSON.parse`:
```ts
	try {
		const parsed = JSON.parse(text) as unknown;
		if (
			parsed !== null &&
			typeof parsed === "object" &&
			!Array.isArray(parsed) &&
			"data" in parsed
		) {
			return (parsed as { data: unknown }).data as T;
		}
		return parsed as T;
	} catch {
```
Коллизии исключены шагом 4.0 (ни один голый ответ не имеет топ-level `data`). `apiFetchBlob`/`apiFetchText` не трогать (не JSON). `toApiError` не трогать (ошибки без конверта).

- [ ] **Step 3: Verify.** `npm run typecheck -w @flux/shared && npm run lint -w @flux/shared && npm run test -w @flux/shared` — PASS.

- [ ] **Step 4: Minor bump + deps.**
`packages/shared/package.json`: `"version": "0.1.18"` → `"0.2.0"`. `web/package.json`, `mobile/package.json`: `"@flux/shared": "0.1.18"` → `"0.2.0"`. Из корня `npm install --cache /tmp/npm-cache` (read-only `~/.npm` в этой среде). `cd mobile && npm run version:sync -- --check`.

- [ ] **Step 5: Commit.**
```bash
git add packages/shared/src/api/client.ts packages/shared/src/api/client.test.ts packages/shared/src/index.ts packages/shared/package.json web/package.json mobile/package.json package-lock.json
git commit -m "feat(shared)!: разворот конверта {data} в apiFetch (minor 0.2.0)"
```
(`index.ts` — только если экспорт `SuccessResponse`-типа понадобится клиентам; по умолчанию не трогать.)

---

### Task 4.3: Клиенты — проверка прозрачности + e2e (M)

Принцип: код `web/src/api/*` и `mobile/src/api/*` идёт через `apiFetch` + zod-схемы внутреннего тела — изменений НЕ требуется. Этот таск — только проверка и правка мест, где прозрачность нарушена.

- [ ] **Step 1: Grep ручного парсинга.** Из корня:
```bash
grep -rn "response\.json()\|\.json() as\|unwrap\|data\.data" web/src mobile/src --include="*.ts" --include="*.tsx" | grep -v test | grep -v node_modules | head -20
```
Ожидается пусто (сырой `response.json()` — только в `sw.ts` и shared-транспорте). Каждое совпадение разобрать: если место читает тело API-ответа напрямую — перевести на `apiFetch` или учесть конверт; зафиксировать в отчёте.

- [ ] **Step 2: E2E-ассёрты тел.** `grep -rn "\.json()\|toEqual.*items\|body\." web/e2e --include="*.ts" | head -20` и `grep -rn "curl.*api/\|jq\|python.*json" backend/e2e web/e2e/real 2>/dev/null | head`. Playwright в основном UI-драйвен (стабы `fake-backend.mjs`/`stubs.ts` — проверить что стабы отдают тела в НОВОМ формате `{data}` либо идут через настоящий apiFetch-путь; если стабы эмулируют сервер — обновить их под конверт, иначе e2e упадёт). `backend/e2e/real/run.sh` — проверить `curl`-проверки тел.

- [ ] **Step 3: Full client gates.**
```bash
cd web && npm run typecheck && npm run lint && npm run test
npm run typecheck -w mobile && npm run lint -w mobile && npm run test -w mobile
```
Ожидается PASS без изменений кода (если что-то красное из-за конверта — значит, прозрачность нарушена: чинить по месту, зафиксировать как отступление).

- [ ] **Step 4: Commit (только если были правки).**
```bash
git add web/e2e web/src mobile/src backend/e2e
git commit -m "test(e2e): стабы и ассёрты под конверт {data}"
```
Если правок не было — коммита нет, зафиксировать «клиенты прозрачны, изменений не потребовалось».

---

### Task 4.4: Общий прогон и единый релиз (S)

- [ ] **Step 1: Backend gates.** `cd backend && go test ./internal/... -count=1`, `golangci-lint run ./...` (0 issues), Semgrep локальными правилами по изменённым файлам.
- [ ] **Step 2: Web e2e.** `cd web && npm run test:e2e` (Playwright, Chromium) на сборке ветки. При падении — разбирать: конверт vs флаки (повторный прогон упавшего спека).
- [ ] **Step 3: Mobile smoke через android_\*.** На emulator-5556 (инструменты `android_device`/`android_app`/`android_ui`/`android_input`/`android_screenshot`/`android_log`, Maestro НЕ использовать): старт приложения против backend ветки, табы → списки (проверка что данные грузятся через конверт) → детали → поиск; скриншоты + лог без крашей. Чек-лист E2E-харнеса — из плана Фазы 5 (краткая версия здесь, полный харнес — там).
- [ ] **Step 4: Единый релиз.** Мерж ветки в master одним merge-коммитом; в release notes — связка версий (backend + shared 0.2.0 + web + mobile) и пометка о ломающем изменении; wiki-апдейт `api-surface`/`mod-shared` (контракт `{data}`) отдельным коммитом с `Wiki-Op: update`.

## Self-Review (выполняется автором плана после написания)

1. **Spec coverage:** конверт backend → 4.1; разворот shared → 4.2; прозрачность клиентов+e2e → 4.3; общий прогон+релиз → 4.4. Health/healthcheck, Paginated, бинарные ответы, text/vtt, 204, ошибки — все особые случаи явно распределены (обернуть / не трогать).
2. **Placeholder scan:** нет TBD/TODO; точные команды grep с ожидаемыми результатами (52/57/0 коллизий); код `OK` и разворота — полностью.
3. **Type consistency:** `SuccessResponse{Data interface{}}`; `parseJSON` возвращает `data as T`; тесты ожидают развёрнутое тело.
4. **Честные оговорки:** число точек (52+57) — baseline на 2026-12-08, перед работой сверить (код мог сдвинуться); `size` может висеть (обход через dist); mobile `versionCode`/app-версии бампить по правилам репозитория при релизе (version:sync --check как ворота).
