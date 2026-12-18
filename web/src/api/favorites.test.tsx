import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
	useFavoriteMedia,
	useFavoriteMediaQuery,
	useToggleArtistFavorite,
	useToggleFavorite,
} from "./favorites";

function jsonResponse(body: unknown, status = 200): Response {
	return new Response(JSON.stringify(body), {
		status,
		headers: { "Content-Type": "application/json" },
	});
}

const client = new QueryClient({
	defaultOptions: { mutations: { retry: false }, queries: { retry: false } },
});

function TestWrapper({ children }: { children: ReactNode }) {
	return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}

afterEach(() => {
	client.clear();
	vi.unstubAllGlobals();
});

describe("useToggleFavorite", () => {
	it("считает POST 409 уже добавленным избранным", async () => {
		vi.stubGlobal(
			"fetch",
			vi
				.fn()
				.mockResolvedValue(
					jsonResponse({ message: "Already in favorites" }, 409),
				),
		);
		const { result } = renderHook(() => useToggleFavorite("video"), {
			wrapper: TestWrapper,
		});
		result.current.mutate({ mediaId: 1, favorite: false });
		await waitFor(() => {
			expect(result.current.isSuccess).toBe(true);
		});
	});

	it("считает DELETE 404 уже удалённым избранным", async () => {
		vi.stubGlobal(
			"fetch",
			vi.fn().mockResolvedValue(jsonResponse({ error: "Not found" }, 404)),
		);
		const { result } = renderHook(() => useToggleFavorite("video"), {
			wrapper: TestWrapper,
		});
		result.current.mutate({ mediaId: 1, favorite: true });
		await waitFor(() => {
			expect(result.current.isSuccess).toBe(true);
		});
	});
});

describe("useFavoriteMedia enabled", () => {
	it("не вызывает queryFn при enabled: false", async () => {
		const fetchMock = vi.fn().mockResolvedValue(jsonResponse([]));
		vi.stubGlobal("fetch", fetchMock);
		const localClient = new QueryClient({
			defaultOptions: { queries: { retry: false } },
		});
		const wrapper = ({ children }: { children: ReactNode }) => (
			<QueryClientProvider client={localClient}>{children}</QueryClientProvider>
		);
		const { result } = renderHook(() => useFavoriteMedia("video", false), {
			wrapper,
		});
		expect(result.current).toEqual([]);
		// Даём отключённому запросу шанс стартовать — его не должно быть.
		await new Promise((resolve) => setTimeout(resolve, 50));
		expect(fetchMock).not.toHaveBeenCalled();
		localClient.clear();
	});
});

describe("useToggleArtistFavorite", () => {
	it("добавляет артиста POST-ом с artist_id", async () => {
		const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ id: 11 }));
		vi.stubGlobal("fetch", fetchMock);
		const { result } = renderHook(() => useToggleArtistFavorite(), {
			wrapper: TestWrapper,
		});
		result.current.mutate({ artistId: 5, favorite: false });
		await waitFor(() => {
			expect(result.current.isSuccess).toBe(true);
		});
		const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
		expect(url).toBe("/api/favorites/artist");
		expect(init.method).toBe("POST");
		expect(JSON.parse(init.body as string)).toEqual({ artist_id: 5 });
	});

	it("убирает артиста DELETE-ом с query-параметром", async () => {
		const fetchMock = vi
			.fn()
			.mockResolvedValue(jsonResponse({ message: "removed" }));
		vi.stubGlobal("fetch", fetchMock);
		const { result } = renderHook(() => useToggleArtistFavorite(), {
			wrapper: TestWrapper,
		});
		result.current.mutate({ artistId: 5, favorite: true });
		await waitFor(() => {
			expect(result.current.isSuccess).toBe(true);
		});
		const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
		expect(url).toBe("/api/favorites/artist?artist_id=5");
		expect(init.method).toBe("DELETE");
	});

	it("считает POST 409 уже добавленным избранным", async () => {
		vi.stubGlobal(
			"fetch",
			vi.fn().mockResolvedValue(jsonResponse({ message: "dup" }, 409)),
		);
		const { result } = renderHook(() => useToggleArtistFavorite(), {
			wrapper: TestWrapper,
		});
		result.current.mutate({ artistId: 5, favorite: false });
		await waitFor(() => {
			expect(result.current.isSuccess).toBe(true);
		});
	});
});

describe("useFavoriteMediaQuery", () => {
	it("загружает все страницы избранного аудио", async () => {
		const pageItem = (id: number) => ({
			id,
			title: `Track ${id}`,
			filename: `${id}.mp3`,
			year: 2026,
			description: "",
			type: "audio",
			artists: [],
			album: "",
			genre: "",
			duration: 100,
			width: 0,
			height: 0,
			file_size: 1,
			view_count: 0,
			created_at: "2026-01-01T00:00:00Z",
			source_url: "",
		});
		const fetchMock = vi
			.fn()
			.mockResolvedValueOnce(
				jsonResponse({
					data: {
						items: [
							{
								id: 11,
								user_id: 1,
								media_id: 1,
								created_at: "2026-01-01T00:00:00Z",
								media: pageItem(1),
							},
						],
						total: 2,
						limit: 1,
						offset: 0,
					},
				}),
			)
			.mockResolvedValueOnce(
				jsonResponse({
					data: {
						items: [
							{
								id: 12,
								user_id: 1,
								media_id: 2,
								created_at: "2026-01-02T00:00:00Z",
								media: pageItem(2),
							},
						],
						total: 2,
						limit: 1,
						offset: 1,
					},
				}),
			);
		vi.stubGlobal("fetch", fetchMock);
		const localClient = new QueryClient({
			defaultOptions: { queries: { retry: false } },
		});
		const wrapper = ({ children }: { children: ReactNode }) => (
			<QueryClientProvider client={localClient}>{children}</QueryClientProvider>
		);
		const { result } = renderHook(() => useFavoriteMediaQuery("audio"), {
			wrapper,
		});
		await waitFor(() => {
			expect(result.current.data).toHaveLength(2);
		});
		expect(result.current.data?.map((item) => item.id)).toEqual([1, 2]);
		expect(fetchMock).toHaveBeenCalledTimes(2);
		expect(String(fetchMock.mock.calls[1]?.[0])).toContain("offset=1");
	});
});
