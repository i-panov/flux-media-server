import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "./client";
import { MAX_SIGN_STREAMS_BATCH, signStreams } from "./streamSign";
import { configureApi, resetApiConfig } from "./transport";

function jsonResponse(body: unknown, status = 200): Response {
	return new Response(JSON.stringify(body), {
		status,
		headers: { "Content-Type": "application/json" },
	});
}

function signedItem(id: number) {
	return { media_id: id, url: `/api/stream/${id}`, expires_at: 100 + id };
}

afterEach(() => {
	vi.unstubAllGlobals();
	resetApiConfig();
});

describe("signStreams", () => {
	it("отправляет батч media_ids и разворачивает конверт data", async () => {
		const fetchMock = vi
			.fn()
			.mockResolvedValue(jsonResponse({ data: { items: [signedItem(7)] } }));
		vi.stubGlobal("fetch", fetchMock);

		const result = await signStreams([7, 7, 0, -1]);

		expect(fetchMock).toHaveBeenCalledWith(
			"/api/media/stream-sign",
			expect.objectContaining({
				method: "POST",
				body: JSON.stringify({ media_ids: [7] }),
			}),
		);
		expect(result).toEqual({
			7: { url: "/api/stream/7", expiresAt: 107 },
		});
	});

	it("без валидных id не ходит в сеть", async () => {
		const fetchMock = vi.fn();
		vi.stubGlobal("fetch", fetchMock);
		await expect(signStreams([])).resolves.toEqual({});
		await expect(signStreams([0, -1])).resolves.toEqual({});
		expect(fetchMock).not.toHaveBeenCalled();
	});

	it("режет больше 8 id на чанки и склеивает ответы", async () => {
		const fetchMock = vi
			.fn()
			.mockResolvedValueOnce(
				jsonResponse({
					data: {
						items: [1, 2, 3, 4, 5, 6, 7, 8].map((id) => signedItem(id)),
					},
				}),
			)
			.mockResolvedValueOnce(
				jsonResponse({ data: { items: [signedItem(9), signedItem(10)] } }),
			);
		vi.stubGlobal("fetch", fetchMock);

		const ids = Array.from({ length: 10 }, (_, index) => index + 1);
		const result = await signStreams(ids);

		expect(MAX_SIGN_STREAMS_BATCH).toBe(8);
		expect(fetchMock).toHaveBeenCalledTimes(2);
		const firstInit = fetchMock.mock.calls[0]?.[1] as RequestInit | undefined;
		const secondInit = fetchMock.mock.calls[1]?.[1] as RequestInit | undefined;
		const bodyOf = (init: RequestInit | undefined): string =>
			typeof init?.body === "string" ? init.body : "";
		expect(JSON.parse(bodyOf(firstInit))).toEqual({
			media_ids: [1, 2, 3, 4, 5, 6, 7, 8],
		});
		expect(JSON.parse(bodyOf(secondInit))).toEqual({
			media_ids: [9, 10],
		});
		expect(Object.keys(result)).toHaveLength(10);
		expect(result[10]).toEqual({ url: "/api/stream/10", expiresAt: 110 });
	});

	it("возвращает только пришедшие id (частичный ответ backend)", async () => {
		vi.stubGlobal(
			"fetch",
			vi
				.fn()
				.mockResolvedValue(
					jsonResponse({ data: { items: [signedItem(1), signedItem(3)] } }),
				),
		);

		const result = await signStreams([1, 2, 3]);

		expect(result[1]).toEqual({ url: "/api/stream/1", expiresAt: 101 });
		expect(result[2]).toBeUndefined();
		expect(result[3]).toEqual({ url: "/api/stream/3", expiresAt: 103 });
	});

	it("пробрасывает ApiError на 400/500", async () => {
		vi.stubGlobal(
			"fetch",
			vi
				.fn()
				.mockResolvedValue(jsonResponse({ error: "too many media_ids" }, 400)),
		);

		const error: unknown = await signStreams([1]).catch(
			(reason: unknown) => reason,
		);
		expect(error).toBeInstanceOf(ApiError);
		expect(error).toMatchObject({ status: 400, message: "too many media_ids" });
	});

	it("отклоняет ответ без items", async () => {
		vi.stubGlobal(
			"fetch",
			vi.fn().mockResolvedValue(jsonResponse({ data: { wrong: [] } })),
		);

		await expect(signStreams([1])).rejects.toThrow();
	});

	it("после 401 обновляет сессию через transport.refresh и повторяет запрос", async () => {
		const refresh = vi.fn().mockResolvedValue(undefined);
		configureApi({
			baseUrl: "/api",
			transport: {
				authHeaders: () => Promise.resolve({}),
				credentials: () => "same-origin",
				refresh,
			},
		});
		const fetchMock = vi
			.fn()
			.mockResolvedValueOnce(jsonResponse({ error: "expired" }, 401))
			.mockResolvedValueOnce(
				jsonResponse({ data: { items: [signedItem(5)] } }),
			);
		vi.stubGlobal("fetch", fetchMock);

		const result = await signStreams([5]);

		expect(refresh).toHaveBeenCalledTimes(1);
		expect(fetchMock).toHaveBeenCalledTimes(2);
		expect(result[5]).toEqual({ url: "/api/stream/5", expiresAt: 105 });
	});
});
