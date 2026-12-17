import { afterEach, describe, expect, it, vi } from "vitest";
import { signStreams } from "./streamSign";

function jsonResponse(body: unknown, status = 200): Response {
	return new Response(JSON.stringify(body), {
		status,
		headers: { "Content-Type": "application/json" },
	});
}

afterEach(() => {
	vi.unstubAllGlobals();
});

describe("signStreams", () => {
	it("отправляет батч media_ids и разворачивает конверт data", async () => {
		const fetchMock = vi.fn().mockResolvedValue(
			jsonResponse({
				data: {
					items: [
						{
							media_id: 7,
							url: "/api/stream/7?exp=1&sig=s",
							expires_at: 100,
						},
					],
				},
			}),
		);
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
			7: { url: "/api/stream/7?exp=1&sig=s", expiresAt: 100 },
		});
	});

	it("без валидных id не ходит в сеть", async () => {
		const fetchMock = vi.fn();
		vi.stubGlobal("fetch", fetchMock);
		await expect(signStreams([])).resolves.toEqual({});
		await expect(signStreams([0, -1])).resolves.toEqual({});
		expect(fetchMock).not.toHaveBeenCalled();
	});
});
