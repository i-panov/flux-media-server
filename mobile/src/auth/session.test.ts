import { beforeEach, describe, expect, it, vi } from "vitest";
import { sessionQueryOptions } from "./session";

const mocks = vi.hoisted(() => ({
	fetchMe: vi.fn(),
	get: vi.fn(),
	del: vi.fn(),
}));

vi.mock("@flux/shared", () => {
	class ApiError extends Error {
		status: number;
		constructor(status: number, message: string) {
			super(message);
			this.status = status;
		}
	}
	class RefreshError extends Error {
		status: number;
		constructor(status: number, message: string) {
			super(message);
			this.status = status;
		}
	}
	return {
		ACCESS_TOKEN_KEY: "access",
		REFRESH_TOKEN_KEY: "refresh",
		ApiError,
		RefreshError,
		fetchMe: mocks.fetchMe,
	};
});

vi.mock("../storage/secureStore", () => ({
	secureStore: { get: mocks.get, del: mocks.del },
}));

const queryFn = sessionQueryOptions().queryFn as (context: {
	signal: AbortSignal;
}) => Promise<unknown>;

describe("fetchSession", () => {
	beforeEach(() => {
		mocks.fetchMe.mockReset();
		mocks.get.mockReset();
		mocks.del.mockReset();
		mocks.del.mockResolvedValue(undefined);
	});

	it("без сохранённых токенов сразу возвращает null без запроса", async () => {
		mocks.get.mockResolvedValue(null);

		await expect(
			queryFn({ signal: new AbortController().signal }),
		).resolves.toBeNull();
		expect(mocks.fetchMe).not.toHaveBeenCalled();
	});

	it("с refresh-токеном запрашивает /auth/me", async () => {
		mocks.get.mockImplementation((key: string) =>
			Promise.resolve(key === "refresh" ? "refresh-token" : null),
		);
		const user = { id: 1, email: "user@example.com", is_admin: false };
		mocks.fetchMe.mockResolvedValue(user);

		await expect(
			queryFn({ signal: new AbortController().signal }),
		).resolves.toEqual(user);
		expect(mocks.fetchMe).toHaveBeenCalledTimes(1);
	});

	it("401 очищает токены и возвращает null", async () => {
		mocks.get.mockResolvedValue("token");
		const { ApiError } = await import("@flux/shared");
		mocks.fetchMe.mockRejectedValue(new ApiError(401, "Unauthorized"));

		await expect(
			queryFn({ signal: new AbortController().signal }),
		).resolves.toBeNull();
		expect(mocks.del).toHaveBeenCalledWith("access");
		expect(mocks.del).toHaveBeenCalledWith("refresh");
	});

	it("429 на refresh не повторяет запросы пачкой", async () => {
		mocks.get.mockResolvedValue("token");
		const { RefreshError } = await import("@flux/shared");
		mocks.fetchMe.mockRejectedValue(
			new RefreshError(429, "Token refresh failed: 429"),
		);

		await expect(
			queryFn({ signal: new AbortController().signal }),
		).rejects.toThrow("Token refresh failed: 429");
		expect(mocks.fetchMe).toHaveBeenCalledTimes(1);
	});
});
