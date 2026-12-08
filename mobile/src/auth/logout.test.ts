import { QueryClient, QueryObserver } from "@tanstack/react-query";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { signOutLocal } from "./logout";
import { emitLocalReset, subscribeLocalReset } from "./reset";
import { sessionQueryKey } from "./session";
import { nextSessionResetState } from "./sessionReset";

const mocks = vi.hoisted(() => ({
	del: vi.fn(),
	get: vi.fn(),
	logout: vi.fn(),
	accessKey: "flux.access",
	refreshKey: "flux.refresh",
}));

vi.mock("@flux/shared", () => ({
	ACCESS_TOKEN_KEY: mocks.accessKey,
	REFRESH_TOKEN_KEY: mocks.refreshKey,
	logout: mocks.logout,
}));

vi.mock("../storage/secureStore", () => ({
	secureStore: { del: mocks.del, get: mocks.get },
}));

describe("локальный выход", () => {
	beforeEach(() => {
		mocks.del.mockReset();
		mocks.get.mockReset();
		mocks.logout.mockReset();
		mocks.del.mockResolvedValue(undefined);
		mocks.get.mockResolvedValue(mocks.refreshKey);
		mocks.logout.mockResolvedValue(undefined);
	});

	it("удаляет оба токена, кэш запросов и сессию", async () => {
		const client = new QueryClient();
		client.setQueryData(["media", "list"], [1, 2]);
		const cancelQueries = vi.spyOn(client, "cancelQueries");
		const removeQueries = vi.spyOn(client, "removeQueries");
		const setQueryData = vi.spyOn(client, "setQueryData");

		await signOutLocal(client);

		expect(mocks.logout).toHaveBeenCalledWith(mocks.refreshKey);
		expect(mocks.del).toHaveBeenNthCalledWith(1, mocks.accessKey);
		expect(mocks.del).toHaveBeenNthCalledWith(2, mocks.refreshKey);
		expect(cancelQueries).toHaveBeenCalledWith();
		expect(removeQueries).toHaveBeenCalledTimes(1);
		expect(setQueryData).toHaveBeenCalledWith(sessionQueryKey, null);
		expect(client.getQueryData(["media", "list"])).toBeUndefined();
	});

	it("mounted observer видит session=null после выхода", async () => {
		const client = new QueryClient();
		client.setQueryData(sessionQueryKey, {
			id: 1,
			email: "user@example.com",
			is_admin: false,
		});
		const seen: unknown[] = [];
		const observer = new QueryObserver(client, {
			queryKey: sessionQueryKey,
			queryFn: async () => null,
			staleTime: Number.POSITIVE_INFINITY,
		});
		const unsubscribe = observer.subscribe((result) => {
			seen.push(result.data);
		});

		await signOutLocal(client);

		expect(seen).toContain(null);
		expect(client.getQueryData(sessionQueryKey)).toBeNull();
		unsubscribe();
	});

	it("не ждёт серверный logout и очищает локальное состояние", async () => {
		// Промис не резолвится: если signOutLocal его ждёт, тест зависнет.
		mocks.logout.mockReturnValue(new Promise<void>(() => undefined));
		const client = new QueryClient();

		await expect(signOutLocal(client)).resolves.toBeUndefined();

		expect(mocks.del).toHaveBeenCalledTimes(2);
		expect(client.getQueryData(sessionQueryKey)).toBeNull();
	});

	it("удаляет оба токена, даже если первый SecureStore.del упал", async () => {
		mocks.del.mockImplementation((key: string) =>
			key === mocks.accessKey
				? Promise.reject(new Error("access storage"))
				: Promise.resolve(),
		);
		const client = new QueryClient();

		await signOutLocal(client);

		expect(mocks.del).toHaveBeenNthCalledWith(1, mocks.accessKey);
		expect(mocks.del).toHaveBeenNthCalledWith(2, mocks.refreshKey);
		expect(client.getQueryData(sessionQueryKey)).toBeNull();
	});

	it("очищает кэш и сессию, даже если SecureStore недоступен", async () => {
		mocks.del.mockRejectedValue(new Error("storage"));
		const client = new QueryClient();

		await signOutLocal(client);

		expect(mocks.del).toHaveBeenCalledTimes(2);
		expect(client.getQueryData(sessionQueryKey)).toBeNull();
	});

	it("сбрасывает shuffle/repeat очереди при выходе", async () => {
		const client = new QueryClient();
		client.setQueryData(sessionQueryKey, {
			id: 1,
			email: "user@example.com",
			is_admin: false,
		});
		// Режимы очереди как в AudioProvider после включения shuffle и
		// repeat all; колбэк — зеркало useLocalReset в AudioProvider.
		let shuffle = true;
		let repeat: "off" | "all" | "one" = "all";
		const clearQueue = vi.fn();
		const unsubscribe = subscribeLocalReset(() => {
			clearQueue();
			shuffle = false;
			repeat = "off";
		});

		await signOutLocal(client);
		// SessionResetProvider реагирует на переход user → null событием
		// сброса; эмулируем его по реальному правилу nextSessionResetState.
		const decision = nextSessionResetState(
			true,
			client.getQueryData(sessionQueryKey),
		);
		expect(decision.reset).toBe(true);
		if (decision.reset) {
			emitLocalReset();
		}
		unsubscribe();

		expect(client.getQueryData(sessionQueryKey)).toBeNull();
		expect(clearQueue).toHaveBeenCalledTimes(1);
		expect(shuffle).toBe(false);
		expect(repeat).toBe("off");
	});
});
