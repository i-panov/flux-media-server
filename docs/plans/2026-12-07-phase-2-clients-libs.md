# Phase 2 (Clients P1 + Library Swaps) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Убрать безусловный polling транскодов и сырой fetch субтитров, заменить 3 самописных куска зрелыми решениями (Mantine-хук, shared-ядро debounce, `p-limit`) без смены поведения.

**Architecture:** Порядок — shared (apiFetchText, core/search, core/debounce) → mobile (source.ts, репоинт) ‖ параллельно web (transcode-интервал, Mantine-хук, p-limit). Удаление старых файлов только после зелёных тестов нового кода. Независимый релиз, backend не трогаем.

**Tech Stack:** TypeScript, React 19, React Native (Expo), Vitest, TanStack Query, `@mantine/hooks` 9.8.2 (уже зависимость web), `p-limit` (новая зависимость web).

---

## File Structure

- Modify: `packages/shared/src/api/client.ts` — добавить `apiFetchText` рядом с `apiFetchBlob`.
- Modify: `packages/shared/src/index.ts` — экспорт `apiFetchText`.
- Test: `packages/shared/src/api/client.test.ts` — блок `apiFetchText`.
- Create: `packages/shared/src/core/search.ts`, `packages/shared/src/core/debounce.ts` — перенос из mobile 1:1.
- Move: `mobile/src/media/debounce.test.ts` → `packages/shared/src/core/debounce.test.ts`, `mobile/src/lib/search.test.ts` → `packages/shared/src/core/search.test.ts` (только замена импортов).
- Modify: `mobile/src/media/source.ts` — `fetchAuthedText` через `apiFetchText`.
- Modify: `mobile/src/media/useDebouncedValue.ts`, `mobile/src/api/media.ts`, `mobile/app/(tabs)/video.tsx`, `mobile/app/(tabs)/audio.tsx`, `mobile/src/components/MediaSearchBar.tsx` — импорты из `@flux/shared`.
- Test: `mobile/src/media/source.test.ts` — новые кейсы `fetchAuthedText`.
- Delete: `mobile/src/media/debounce.ts`, `mobile/src/lib/search.ts` (после репоинта).
- Modify: `web/src/api/transcode.ts` — условный `refetchInterval` + предикат.
- Test: `web/src/api/transcode.test.ts` — предикат + hook-тест.
- Modify (6 файлов): `web/src/features/{video/VideoPage,audio/AudioPage,memes/MemesPage,collections/AddMediaToCollectionModal,catalog/AddToCatalogButton,catalog/admin/MediaPicker}.tsx` — Mantine-хук.
- Delete: `web/src/hooks/useDebouncedValue.ts`.
- Modify: `web/package.json` (+lock) — добавить `p-limit`.
- Modify: `web/src/features/upload/useUploadQueue.ts` — `p-limit` вместо семафора.
- Test: `web/src/features/upload/uploadLimit.test.ts` (новый), delete `uploadSemaphore.test.ts`, delete `uploadSemaphore.ts`.
- Modify: `packages/shared/package.json` (`0.1.17` → `0.1.18`), `web/package.json:41`, `mobile/package.json:7` (`@flux/shared` → `0.1.18`) + root `package-lock.json`.

---

### Task 0: Baseline (S)

- [ ] **Step 1:** Зафиксировать: `cd web && npm run size` (ожидается JS ≤700 КБ, CSS 372 КБ > лимита 350 — Фаза 2 лимит не меняет, критерий «не хуже baseline»); число тестовых файлов shared/web/mobile.
- [ ] **Step 2:** Убедиться, что ветка/CI зелёные до изменений.

---

### Task 1: `apiFetchText` в shared (S)

**Files:** `packages/shared/src/api/client.ts`, `packages/shared/src/index.ts`, `packages/shared/src/api/client.test.ts`.

- [ ] **Step 1: Write the failing test.** В `client.test.ts` добавить импорт `apiFetchText`:
```ts
import { ApiError, apiFetch, apiFetchBlob, apiFetchText, getHealth } from "./client";
```
и блок (образец — соседний `apiFetchBlob`-кейс):
```ts
describe("apiFetchText", () => {
	it("проходит refresh и отдаёт текст без JSON-парсинга", async () => {
		const fetchMock = vi
			.fn()
			.mockResolvedValueOnce(jsonResponse({ error: "expired" }, 401))
			.mockResolvedValueOnce(jsonResponse({ ok: true }))
			.mockResolvedValueOnce(
				new Response("WEBVTT\n\n00:00.000 --> 00:01.000\nHi"),
			);
		vi.stubGlobal("fetch", fetchMock);

		await expect(apiFetchText("/media/1/subs")).resolves.toContain("WEBVTT");
		expect(fetchMock).toHaveBeenCalledTimes(3);
	});

	it("пробрасывает HTTP-ошибку текстом без маскировки", async () => {
		vi.stubGlobal(
			"fetch",
			vi.fn().mockResolvedValue(new Response("nope", { status: 500 })),
		);
		await expect(apiFetchText("/media/1/subs")).rejects.toMatchObject({
			status: 500,
		});
	});
```

- [ ] **Step 2: Run test to verify it fails.**

Run: `npm run test -w @flux/shared -- run packages/shared/src/api/client.test.ts` (из корня; либо `cd packages/shared && npx vitest run src/api/client.test.ts`).
Expected: FAIL — `apiFetchText` не экспортируется.

- [ ] **Step 3: Write minimal implementation.** В `client.ts` после `apiFetchBlob` (`:110–114`):
```ts
// Текстовые ответы (субтитры WebVTT) нужны с тем же refresh-путём,
// что и JSON/Blob: сырой fetch падал 401 после истечения access-токена.
export function apiFetchText(path: string, init?: RequestInit): Promise<string> {
	return requestWithRefresh<string>(path, init, true, (response) =>
		response.text(),
	);
}
```
В `index.ts` в список из `./api/client` добавить `apiFetchText` после `apiFetchBlob` (алфавитный порядок). `web/src/api/client.ts` не трогать — это `export * from "@flux/shared"`, функция появится в web автоматически.

- [ ] **Step 4: Run test to verify it passes.**

Run: `npm run typecheck -w @flux/shared && npm run lint -w @flux/shared && npm run test -w @flux/shared`
Expected: PASS.

- [ ] **Step 5: Commit.**

```bash
git add packages/shared/src/api/client.ts packages/shared/src/index.ts packages/shared/src/api/client.test.ts
git commit -m "feat(shared): apiFetchText с refresh-путём для субтитров"
```

---

### Task 2: `search` + `debounce` → `shared/core/` (S)

- [ ] **Step 1: Create the files 1:1.** Новый `packages/shared/src/core/search.ts` — точная копия `mobile/src/lib/search.ts` (14 строк: `SortOrder`, `normalizeSearchQuery`, `nextSort`). Новый `packages/shared/src/core/debounce.ts` — точная копия `mobile/src/media/debounce.ts` (32 строки: `SEARCH_DEBOUNCE_MS`, `DebouncedValueScheduler`, `createDebouncedValue`). В `packages/shared/src/index.ts` добавить:
```ts
export * from "./core/debounce";
export * from "./core/search";
```
(рядом с остальными `export * from "./core/..."`, по алфавиту: audioQueue, debounce, downloads, format, lyricsSync, media, search, webvtt).

- [ ] **Step 2: Move the tests.** Скопировать `mobile/src/media/debounce.test.ts` → `packages/shared/src/core/debounce.test.ts` с заменой импорта `./debounce` → `./debounce` (тот же относительный путь, замена не нужна — проверить что путь резолвится). Скопировать `mobile/src/lib/search.test.ts` → `packages/shared/src/core/search.test.ts` (импорт `./search` — без изменений). Mobile-копии пока НЕ удалять.

- [ ] **Step 3: Run to verify.** `npm run typecheck -w @flux/shared && npm run lint -w @flux/shared && npm run test -w @flux/shared`. Expected: PASS (старые mobile-тесты тоже пока зелёные — дубли временно живут в обоих местах).

- [ ] **Step 4: Commit.**

```bash
git add packages/shared/src/core/search.ts packages/shared/src/core/debounce.ts packages/shared/src/core/search.test.ts packages/shared/src/core/debounce.test.ts packages/shared/src/index.ts
git commit -m "feat(shared): search и debounce-ядро из mobile в shared"
```

---

### Task 3: Mobile — `source.ts` + репоинт (S)

**Files:** `mobile/src/media/source.ts`, `mobile/src/media/useDebouncedValue.ts:2-3`, `mobile/src/api/media.ts:16`, `mobile/app/(tabs)/video.tsx:26`, `mobile/app/(tabs)/audio.tsx:14`, `mobile/src/components/MediaSearchBar.tsx:5`, `mobile/src/media/source.test.ts`; удалить `mobile/src/media/debounce.ts`, `mobile/src/lib/search.ts`.

- [ ] **Step 1: Write the failing test.** В `mobile/src/media/source.test.ts` добавить импорт `vi` и `fetchAuthedText`, в существующий `afterEach` добавить `vi.unstubAllGlobals()`:
```ts
import { type AuthTransport, configureApi, resetApiConfig } from "@flux/shared";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
	artistCoverPath,
	authSource,
	coverPath,
	fetchAuthedText,
	isHttpSourceUrl,
	streamPath,
	thumbPath,
} from "./source";
```
(остальные импорты/хелперы `BASE_URL`, `TOKEN`, `fakeTransport`, `configure`, `afterEach(resetApiConfig)` — уже есть в файле; добавить только `vi`, `fetchAuthedText` и `vi.unstubAllGlobals()` в `afterEach`). Новые кейсы:
```ts
describe("fetchAuthedText", () => {
	it("режет чужой origin до запроса", async () => {
		configure(BASE_URL);
		const fetchMock = vi.fn();
		vi.stubGlobal("fetch", fetchMock);
		await expect(fetchAuthedText("https://evil.example/subs.vtt")).rejects.toThrow(
			"Cross-origin subtitle URL rejected",
		);
		expect(fetchMock).not.toHaveBeenCalled();
	});

	it("401 → refresh → повтор с новым токеном", async () => {
		const headers: Record<string, string> = { Authorization: "Bearer old" };
		configureApi({
			baseUrl: BASE_URL,
			transport: {
				authHeaders: async () => ({ ...headers }),
				credentials: () => undefined,
				refresh: async () => {
					headers.Authorization = "Bearer new";
				},
			},
		});
		const fetchMock = vi
			.fn()
			.mockResolvedValueOnce(
				new Response(JSON.stringify({ error: "expired" }), {
					status: 401,
					headers: { "Content-Type": "application/json" },
				}),
			)
			.mockResolvedValueOnce(new Response("WEBVTT payload", { status: 200 }));
		vi.stubGlobal("fetch", fetchMock);

		await expect(fetchAuthedText("/media/1/subs")).resolves.toBe("WEBVTT payload");
		expect(fetchMock).toHaveBeenCalledTimes(2);
		expect(fetchMock).toHaveBeenLastCalledWith(
			"https://media.example/api/media/1/subs",
			expect.objectContaining({ signal: expect.any(AbortSignal) }),
		);
	});
});
```

- [ ] **Step 2: Run test to verify it fails.**

Run: `npm run test -w mobile -- run src/media/source.test.ts` (из корня; либо `cd mobile && npx vitest run src/media/source.test.ts`).
Expected: FAIL — `fetchAuthedText` не экспортируется / второй кейс падает (401 не триггерит refresh).

- [ ] **Step 3: Write minimal implementation.** В `mobile/src/media/source.ts`:
(a) Импорт: `import { getApiConfig } from "@flux/shared";` → `import { apiFetchText, getApiConfig } from "@flux/shared";`
(b) Заменить тело `fetchAuthedText` (строки 53–80), сохранив guard и таймаут:
```ts
// Текст по серверному пути (/media/...): идёт через apiFetchText —
// с тем же refresh-путём, что JSON. baseUrl содержит /api, поэтому
// префикс отрезаем, иначе получили бы /api/api/....
const API_PATH_PREFIX = /^\/api(?=\/|$)/i;

function toServerPath(target: URL, origin: string): string {
	const path = target.toString().slice(origin.length).replace(API_PATH_PREFIX, "");
	return path.startsWith("/") ? path : `/${path}`;
}

export async function fetchAuthedText(path: string): Promise<string> {
	const { baseUrl } = getApiConfig();
	const origin = baseUrl.replace(API_SUFFIX, "");
	const target = new URL(
		HTTP_URL_START.test(path)
			? path
			: `${origin}${path.startsWith("/") ? "" : "/"}${path}`,
	);
	// Bearer уходит только на свой сервер: абсолютный URL из ответа API
	// не должен уводить токен на чужой origin.
	if (target.origin !== new URL(origin).origin) {
		throw new Error("Cross-origin subtitle URL rejected");
	}
	const controller = new AbortController();
	const timer = setTimeout(() => controller.abort(), 15_000);
	try {
		return await apiFetchText(toServerPath(target, origin), {
			signal: controller.signal,
		});
	} finally {
		clearTimeout(timer);
	}
}
```
`authHeadersOnce` НЕ удалять — его использует `authSource`.

(c) Репоинт 5 импортов на `@flux/shared` (имена те же — `normalizeSearchQuery`, `nextSort`, `SortOrder`, `createDebouncedValue`, `SEARCH_DEBOUNCE_MS`):
- `mobile/src/media/useDebouncedValue.ts:2-3` → `import { normalizeSearchQuery } from "@flux/shared";` и `import { createDebouncedValue, SEARCH_DEBOUNCE_MS } from "@flux/shared";`
- `mobile/src/api/media.ts:16` → `import { normalizeSearchQuery, type SortOrder } from "@flux/shared";`
- `mobile/app/(tabs)/video.tsx:26` → `import { normalizeSearchQuery, type SortOrder } from "@flux/shared";`
- `mobile/app/(tabs)/audio.tsx:14` → `import { normalizeSearchQuery, type SortOrder } from "@flux/shared";`
- `mobile/src/components/MediaSearchBar.tsx:5` → `import { nextSort, type SortOrder } from "@flux/shared";`
(d) Удалить `mobile/src/media/debounce.ts` и `mobile/src/lib/search.ts`. Других импортёров нет (проверено grep по `media/debounce` и `lib/search` — только перечисленные файлы).

- [ ] **Step 4: Run to verify.** `npm run typecheck -w mobile && npm run lint -w mobile && npm run test -w mobile`. Expected: PASS.

- [ ] **Step 5: Commit.**

```bash
git add mobile/src/media/source.ts mobile/src/media/source.test.ts mobile/src/media/useDebouncedValue.ts mobile/src/api/media.ts "mobile/app/(tabs)/video.tsx" "mobile/app/(tabs)/audio.tsx" mobile/src/components/MediaSearchBar.tsx mobile/src/media/debounce.ts mobile/src/lib/search.ts
git commit -m "feat(mobile): субтитры через apiFetchText, debounce/search из shared"
```

---

### Task 4: P1-4 — условный polling транскодов (S)

**Files:** `web/src/api/transcode.ts`, `web/src/api/transcode.test.ts`.

- [ ] **Step 1: Write the failing test.** В `transcode.test.ts` добавить:
```ts
// Предикат активности очереди (импортировать из "./transcode").
import { isTranscodeActive } from "./transcode";

describe("isTranscodeActive", () => {
	it.each(["queued", "processing"])("активен: %s", (status) => {
		expect(isTranscodeActive(status)).toBe(true);
	});
	it.each(["done", "error", "cancelled", ""])("терминален: %s", (status) => {
		expect(isTranscodeActive(status)).toBe(false);
	});
});
```
Hook-тест (рядом, по образцу `admin-hooks.test.tsx` — `QueryClientProvider` + `renderHook` из `@testing-library/react`):
```tsx
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { useTranscodesQuery } from "./transcode";

function wrapper({ children }: { children: ReactNode }) {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}

it("пустая очередь — повторных запросов нет", async () => {
	const fetchMock = vi.fn().mockResolvedValue(
		new Response(JSON.stringify([]), {
			status: 200,
			headers: { "Content-Type": "application/json" },
		}),
	);
	vi.stubGlobal("fetch", fetchMock);
	const { result } = renderHook(() => useTranscodesQuery(), { wrapper });
	await waitFor(() => expect(result.current.isSuccess).toBe(true));
	expect(fetchMock).toHaveBeenCalledTimes(1);
	await new Promise((r) => setTimeout(r, 2100));
	expect(fetchMock).toHaveBeenCalledTimes(1);
});
```
(`vi`, `describe/it/expect` импортировать из `vitest`; `afterEach(() => vi.unstubAllGlobals())`.)

- [ ] **Step 2: Run test to verify it fails.**

Run: `cd web && npx vitest run src/api/transcode.test.ts`
Expected: FAIL — `isTranscodeActive` не экспортируется.

- [ ] **Step 3: Write minimal implementation.** В `transcode.ts`:
```ts
export function isTranscodeActive(status: string): boolean {
	return status === "queued" || status === "processing";
}

export function useTranscodesQuery(options?: { enabled?: boolean }) {
	return useQuery({
		queryKey: ["admin", "transcodes"],
		queryFn: ({ signal }) => listTranscodes(signal),
		retry: false,
		refetchOnWindowFocus: false,
		refetchInterval: (query) =>
			(query.state.data ?? []).some((item) => isTranscodeActive(item.status))
				? 2000
				: false,
		enabled: options?.enabled ?? true,
	});
}
```
(паттерн — `useMediaLoaderJobs` из `web/src/api/mediaLoader.ts:15-16`; пара `queued`/`processing` — та же, что `isActive` в `TranscodeQueueTable.tsx:43-44`).

- [ ] **Step 4: Run to verify.** `cd web && npx vitest run src/api/transcode.test.ts && npm run typecheck`. Expected: PASS.

- [ ] **Step 5: Commit.**

```bash
git add web/src/api/transcode.ts web/src/api/transcode.test.ts
git commit -m "fix(web): polling транскодов только при активной очереди"
```

---

### Task 5: Mantine-хук вместо своего (S)

Сигнатура Mantine (`@mantine/hooks` 9.8.2, уже зависимость, экспорт проверен в `node_modules`): `useDebouncedValue(value, wait, options?) → [value, cancel, {cancel, flush}]`, `leading` по умолчанию `false` — поведение совпадает. Trim — обёрткой на входе (текущий хук тримит при применении; обёртка тримит и initial — небольшое выравнивание, осознанно).

- [ ] **Step 1: Replace the 6 call sites.** В каждом файле заменить импорт и вызов (delay везде дефолтный 300):
  1. `web/src/features/video/VideoPage.tsx:24,244`:
     `import { useDebouncedValue } from "../../hooks/useDebouncedValue";` → `import { useDebouncedValue } from "@mantine/hooks";`
     `const debounced = useDebouncedValue(query);` → `const [debounced] = useDebouncedValue(query.trim(), 300);`
  2. `web/src/features/audio/AudioPage.tsx:16,34` — та же замена (`debounced`, `query`).
  3. `web/src/features/memes/MemesPage.tsx:14,27` — та же замена (`debounced`, `query`).
  4. `web/src/features/collections/AddMediaToCollectionModal.tsx:18,74` — та же замена (`debounced`, `query`).
  5. `web/src/features/catalog/AddToCatalogButton.tsx:29,84`:
     `import { useDebouncedValue } from "../../hooks/useDebouncedValue";` → `import { useDebouncedValue } from "@mantine/hooks";`
     `const query = useDebouncedValue(search);` → `const query = useDebouncedValue(search.trim(), 300)[0];`
  6. `web/src/features/catalog/admin/MediaPicker.tsx:17,32`:
     `import { useDebouncedValue } from "../../../hooks/useDebouncedValue";` → `import { useDebouncedValue } from "@mantine/hooks";`
     `const query = useDebouncedValue(search);` → `const query = useDebouncedValue(search.trim(), 300)[0];`

- [ ] **Step 2: Delete the old hook.** Удалить `web/src/hooks/useDebouncedValue.ts`. Других импортёров нет (проверено grep — только 6 файлов выше).

- [ ] **Step 3: Run to verify.** `cd web && npm run typecheck && npm run lint && npm run test`. Typecheck здесь ловец пропусков (тип сменился `string` → кортеж). Expected: PASS. Существующие тесты страниц поиска — как регрессия; при расхождении ожиданий дебаунса обновить.

- [ ] **Step 4: Commit.**

```bash
git add web/src/features/video/VideoPage.tsx web/src/features/audio/AudioPage.tsx web/src/features/memes/MemesPage.tsx web/src/features/collections/AddMediaToCollectionModal.tsx web/src/features/catalog/AddToCatalogButton.tsx web/src/features/catalog/admin/MediaPicker.tsx web/src/hooks/useDebouncedValue.ts
git commit -m "refactor(web): debounce через @mantine/hooks вместо своего"
```

---

### Task 6: `uploadSemaphore` → `p-limit`, только web (S, с запасом M при ESM-бое)

- [ ] **Step 1: Add the dependency (пробный импорт).** Run из корня: `npm install p-limit -w flux-web`. Проверить, что резолвится под Vitest 5 / Vite 8: временный (не коммитить) тест `web/src/features/upload/plimit-probe.test.ts`:
```ts
import { expect, it } from "vitest";
import pLimit from "p-limit";

it("p-limit импортируется и держит лимит", async () => {
	const limit = pLimit(2);
	let active = 0;
	let maxActive = 0;
	const run = () =>
		limit(async () => {
			active += 1;
			maxActive = Math.max(maxActive, active);
			await new Promise((r) => setTimeout(r, 10));
			active -= 1;
		});
	await Promise.all([run(), run(), run()]);
	expect(maxActive).toBe(2);
});
```
Run: `cd web && npx vitest run src/features/upload/plimit-probe.test.ts`.
Если ESM-ошибка импорта → fallback: `npm install p-limit@^3.1.0 -w flux-web` (CJS, Vitest переваривает через interop) и повторить. Удалить probe-файл после проверки (его заменит постоянный тест шага 4).

- [ ] **Step 2: Rewrite the pipeline (TDD: постоянный тест).** Создать `web/src/features/upload/uploadLimit.test.ts` с тестом из шага 1 (тот же код, describe `"upload concurrency limit"`). Убедиться, что зелёный — это и есть падавший-потом-зелёный тест на новую зависимость.

- [ ] **Step 3: Replace the gate.** В `web/src/features/upload/useUploadQueue.ts`:
(a) Импорт: `import { createUploadSemaphore, type UploadSemaphore } from "./uploadSemaphore";` → `import pLimit from "p-limit";`
(b) Поле контекста: `gate: UploadSemaphore;` → `limit: ReturnType<typeof pLimit>;`
(c) `runUploadPipeline` целиком заменить на:
```ts
// POST под лимитером, затем независимый поллинг серверной обработки.
// Слот освобождается сразу после enqueue: зависший transcode не стопит
// загрузку следующих файлов (лимитер держит только POST-фазу).
async function runUploadPipeline(ctx: PipelineContext): Promise<void> {
	const job = await ctx.limit(async (): Promise<QueueItem["job"]> => {
		if (ctx.shouldAbort()) {
			return null;
		}
		ctx.update({ status: "uploading" });
		const enqueued = await enqueueUpload(ctx.item.file, ctx.item.type, ctx.force);
		if (ctx.shouldAbort()) {
			// Отменили, пока запрос летел: задание на сервере всё же
			// создано — гасим его.
			void cancelUploadJob(enqueued.jobType, enqueued.jobId).catch(
				() => undefined,
			);
			return null;
		}
		const next: NonNullable<QueueItem["job"]> = {
			id: enqueued.jobId,
			kind: enqueued.jobType,
		};
		ctx.rememberJob(next);
		ctx.update({ status: "processing", job: next });
		return next;
	});
	if (job !== null) {
		await pollJob(ctx, job);
	}
}
```
(d) Инициализация (`:176-179`):
```ts
	const semaphore = useRef<UploadSemaphore | null>(null);
	if (semaphore.current === null) {
		semaphore.current = createUploadSemaphore(MAX_PARALLEL_UPLOADS);
	}
```
→
```ts
	const limit = useRef<ReturnType<typeof pLimit> | null>(null);
	if (limit.current === null) {
		limit.current = pLimit(MAX_PARALLEL_UPLOADS);
	}
```
(e) `makeContext` (`:256-277`): параметр `gate: UploadSemaphore` → `limit: ReturnType<typeof pLimit>`, поле `gate,` → `limit,`.
(f) Оба места вызова (`:310-314`, `:355-359`):
```ts
			const gate = semaphore.current;
			if (gate === null) {
				return;
			}
			await runUploadPipeline(makeContext(item, force, token, gate));
```
→
```ts
			const currentLimit = limit.current;
			if (currentLimit === null) {
				return;
			}
			await runUploadPipeline(makeContext(item, force, token, currentLimit));
```
(второй вызов — с `makeContext(item, false, token, ...)` и `await pollJob(...)` рядом; меняется только получение лимита и передача).
(g) Удалить `web/src/features/upload/uploadSemaphore.ts` и `web/src/features/upload/uploadSemaphore.test.ts`.

- [ ] **Step 4: Run to verify.** `cd web && npm run typecheck && npm run test && npm run size`. `size-limit` должен быть не хуже baseline Фазы 0. Expected: PASS.

- [ ] **Step 5: Commit.**

```bash
git add web/package.json package-lock.json web/src/features/upload/useUploadQueue.ts web/src/features/upload/uploadLimit.test.ts web/src/features/upload/uploadSemaphore.ts web/src/features/upload/uploadSemaphore.test.ts
git commit -m "refactor(web): p-limit вместо самописного семафора загрузок"
```

---

### Task 7: Версии и ворота (S)

- [ ] **Step 1: Bump versions.** `packages/shared/package.json`: `"version": "0.1.17"` → `"0.1.18"` (изменения совместимые — patch). `web/package.json:41` и `mobile/package.json:7`: `"@flux/shared": "0.1.17"` → `"0.1.18"`. Затем из корня `npm install` (обновить `package-lock.json`).
- [ ] **Step 2: Mobile version check.** `cd mobile && npm run version:sync -- --check` (app.json/version-code в синхроне).
- [ ] **Step 3: Full gates.**
```bash
npm run typecheck -w @flux/shared && npm run lint -w @flux/shared && npm run test -w @flux/shared
cd web && npm run typecheck && npm run lint && npm run test && npm run lint:deadcode && npm run size
npm run typecheck -w mobile && npm run lint -w mobile && npm run test -w mobile
```
Expected: всё зелёное, `size` не хуже baseline.
- [ ] **Step 4: Commit.**

```bash
git add packages/shared/package.json web/package.json mobile/package.json package-lock.json
git commit -m "chore: shared 0.1.18 после Фазы 2"
```

---

## Self-Review (выполняется автором плана после написания)

1. **Spec coverage:** P1-4 → Task 4; P1-5 → Tasks 1+3; замены → Tasks 2+5+6; версии/ворота → Task 7. E2E-харнес — не здесь (Фаза 5 спека).
2. **Placeholder scan:** нет TBD/«аналогично»; каждый шаг — с кодом и командой; места с поиском (grep) — только подтверждение отсутствия других импортёров, с точными шаблонами.
3. **Type consistency:** `apiFetchText(path, init?)` совпадает в shared-определении, mobile-использовании и тестах; `isTranscodeActive(status: string)` — в предикате, тесте и хуке; `toServerPath(target, origin)` — в определении и вызове; `pLimit(MAX_PARALLEL_UPLOADS)` с `MAX_PARALLEL_UPLOADS = 2` без изменений.
