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

const BASE_URL = "https://media.example/api";
const TOKEN = "test-access-token";

function fakeTransport(
	headers: Record<string, string> = { Authorization: `Bearer ${TOKEN}` },
): AuthTransport {
	return {
		authHeaders: async () => headers,
		credentials: () => undefined,
		refresh: async () => {},
	};
}

function configure(baseUrl: string, headers?: Record<string, string>): void {
	configureApi({ baseUrl, transport: fakeTransport(headers) });
}

// Конфиг общий для всего рантайма: после каждого теста возвращаем дефолт,
// иначе порядок тестов начнёт влиять на результат.
afterEach(() => {
	resetApiConfig();
	vi.unstubAllGlobals();
});

describe("media paths", () => {
	it("строит пути стрима, превью и обложки", () => {
		expect(streamPath(42)).toBe("/media/42/stream");
		expect(thumbPath(42)).toBe("/media/42/thumb");
		expect(coverPath(42)).toBe("/media/42/cover");
	});
});

describe("artistCoverPath", () => {
	it("добавляет cache-buster из updated_at", () => {
		expect(artistCoverPath(7, "2026-11-10T18:00:00Z")).toBe(
			"/artists/7/cover?v=2026-11-10T18%3A00%3A00Z",
		);
		expect(artistCoverPath(7, "")).toBe("/artists/7/cover?v=");
	});
});

describe("authSource", () => {
	it("добавляет Bearer-заголовок после логина", async () => {
		configure(BASE_URL);

		const source = await authSource(streamPath(7));

		expect(source.headers).toEqual({ Authorization: `Bearer ${TOKEN}` });
		expect(source.uri).toBe(`${BASE_URL}/media/7/stream`);
	});

	it("не даёт двойной слэш при baseUrl с хвостовым слэшем", async () => {
		configure(`${BASE_URL}/`);

		const source = await authSource(thumbPath(7));

		expect(source.uri).toBe(`${BASE_URL}/media/7/thumb`);
		expect(new URL(source.uri).pathname).toBe("/api/media/7/thumb");
	});

	it("добавляет ведущий слэш, если путь его не содержит", async () => {
		configure(BASE_URL);

		const source = await authSource("media/7/cover");

		expect(source.uri).toBe(`${BASE_URL}/media/7/cover`);
	});

	it("без сессии отдаёт пустые заголовки", async () => {
		configure(BASE_URL, {});

		const source = await authSource(streamPath(7));

		expect(source.headers).toEqual({});
	});

	it("не кеширует заголовки между вызовами", async () => {
		let token = "first-token";
		configureApi({
			baseUrl: BASE_URL,
			transport: {
				...fakeTransport(),
				authHeaders: async () => ({ Authorization: `Bearer ${token}` }),
			},
		});

		const first = await authSource(streamPath(1));
		token = "second-token";
		const second = await authSource(streamPath(1));

		expect(first.headers.Authorization).toBe("Bearer first-token");
		expect(second.headers.Authorization).toBe("Bearer second-token");
	});
});

describe("source URL validation", () => {
	it("принимает только абсолютные http(s)-ссылки", () => {
		expect(isHttpSourceUrl("https://example.com/watch?v=1")).toBe(true);
		expect(isHttpSourceUrl("http://example.com")).toBe(true);
		expect(isHttpSourceUrl("  https://example.com/path  ")).toBe(true);
	});

	it("отсекает опасные и относительные схемы", () => {
		expect(isHttpSourceUrl("javascript:alert(1)")).toBe(false);
		expect(isHttpSourceUrl("file:///etc/passwd")).toBe(false);
		expect(isHttpSourceUrl("data:text/html,hi")).toBe(false);
		expect(isHttpSourceUrl("/media/1")).toBe(false);
		expect(isHttpSourceUrl("example.com")).toBe(false);
	});

	it("не пропускает пустую ссылку и URL без хоста", () => {
		expect(isHttpSourceUrl("")).toBe(false);
		expect(isHttpSourceUrl("https://")).toBe(false);
		expect(isHttpSourceUrl("https:///path")).toBe(false);
		expect(isHttpSourceUrl("https://exa mple.com")).toBe(false);
	});
});

describe("fetchAuthedText", () => {
	it("режет чужой origin до запроса", async () => {
		configure(BASE_URL);
		const fetchMock = vi.fn();
		vi.stubGlobal("fetch", fetchMock);
		await expect(
			fetchAuthedText("https://evil.example/subs.vtt"),
		).rejects.toThrow("Cross-origin subtitle URL rejected");
		expect(fetchMock).not.toHaveBeenCalled();
	});

	it("401 → refresh → повтор с новым токеном", async () => {
		const headers: Record<string, string> = { Authorization: "Bearer old" };
		configureApi({
			baseUrl: BASE_URL,
			transport: {
				authHeaders: async () => ({ ...headers }),
				credentials: () => undefined,
				refresh: () => {
					headers.Authorization = "Bearer new";
					return Promise.resolve();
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

		await expect(fetchAuthedText("/media/1/subs")).resolves.toBe(
			"WEBVTT payload",
		);
		expect(fetchMock).toHaveBeenCalledTimes(2);
		expect(fetchMock).toHaveBeenLastCalledWith(
			"https://media.example/api/media/1/subs",
			expect.objectContaining({ signal: expect.any(AbortSignal) }),
		);
	});
});
