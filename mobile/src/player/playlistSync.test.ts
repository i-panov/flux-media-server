import {
	type AudioQueueState,
	configureApi,
	type Media,
	resetApiConfig,
	signStreams,
} from "@flux/shared";
import type { AudioPlaylist } from "expo-audio";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
	type AudioWindowEntry,
	applyAudioWindow,
	nextWindowRenewalMs,
	resolveWindowEntries,
} from "./playlistSync";

vi.mock("@flux/shared", async (importOriginal) => {
	const actual = await importOriginal<typeof import("@flux/shared")>();
	return { ...actual, signStreams: vi.fn() };
});

const signStreamsMock = vi.mocked(signStreams);

const FAR_FUTURE = 9999999999;
const STREAM_URL_1 = "/api/stream/1";
const STREAM_URL_2 = "/api/stream/2";
const STREAM_URL_3 = "/api/stream/3";

function media(id: number): Media {
	return {
		id,
		title: `Track ${id}`,
		filename: `${id}.mp3`,
		year: 2026,
		description: "",
		type: "audio",
		artists: [],
		album: "",
		genre: "",
		duration: 120,
		width: 0,
		height: 0,
		file_size: 1,
		thumbnail_url: "",
		cover_url: "",
		view_count: 0,
		created_at: "2026-01-01T00:00:00Z",
		source_url: "",
	};
}

function queue(ids: number[], index = 0): AudioQueueState {
	return { items: ids.map(media), index };
}

function entry(queueIndex: number, uri?: string): AudioWindowEntry {
	return {
		queueIndex,
		media: media(queueIndex + 1),
		uri: uri ?? `https://h/api/stream/${queueIndex + 1}`,
		isLocal: false,
		expiresAt: FAR_FUTURE,
	};
}

interface FakePlaylist extends AudioPlaylist {
	calls: string[];
	sourcesList: string[];
	forceCurrentIndex: (index: number) => void;
}

function fakePlaylist(): FakePlaylist {
	const calls: string[] = [];
	const sourcesList: string[] = [];
	const state = { currentIndex: 0, playing: false };
	const playlist = {
		calls,
		sourcesList,
		playing: false,
		get currentIndex() {
			return state.currentIndex;
		},
		get currentTime() {
			return 0;
		},
		loop: "none" as "none" | "single" | "all",
		forceCurrentIndex(index: number) {
			state.currentIndex = index;
		},
		pause() {
			calls.push("pause");
			state.playing = false;
		},
		play() {
			calls.push("play");
			state.playing = true;
		},
		clear() {
			calls.push("clear");
			sourcesList.length = 0;
			state.currentIndex = 0;
		},
		add(source: { uri: string }) {
			calls.push(`add:${source.uri}`);
			sourcesList.push(source.uri);
		},
		remove(index: number) {
			calls.push(`remove:${index}`);
			sourcesList.splice(index, 1);
			if (index <= state.currentIndex) {
				state.currentIndex = Math.max(0, state.currentIndex - 1);
			}
		},
		skipTo(index: number) {
			calls.push(`skipTo:${index}`);
			state.currentIndex = index;
		},
		seekTo: vi.fn(async () => undefined),
	} as unknown as FakePlaylist;

	Object.defineProperty(playlist, "trackCount", {
		get() {
			return sourcesList.length;
		},
	});
	Object.defineProperty(playlist, "playing", {
		get() {
			return state.playing;
		},
		set(value: boolean) {
			state.playing = value;
		},
	});
	return playlist;
}

function playablePlaylist(entries: AudioWindowEntry[], currentIndex: number) {
	const playlist = fakePlaylist();
	for (const e of entries) {
		playlist.add({ uri: e.uri });
	}
	playlist.forceCurrentIndex(currentIndex);
	playlist.calls.length = 0;
	return playlist;
}

describe("playlistSync.applyAudioWindow", () => {
	it("естественный переход: инкрементально сдвигает окно без rebuild", () => {
		const existing = [entry(0), entry(1), entry(2), entry(3)];
		// Нативный плейлист уже перешёл на следующий трек (слот 2, queueIndex 2).
		const playlist = playablePlaylist(existing, 2);
		const target = [entry(1), entry(2), entry(3), entry(4)];
		const result = applyAudioWindow({
			playlist,
			existing,
			target,
			currentSlot: 1,
			loopMode: "none",
			desiredPlaying: true,
		});
		expect(result.rebuilt).toBe(false);
		expect(result.entries).toEqual(target);
		expect(playlist.calls).toContain("remove:0");
		expect(playlist.calls).toContain(`add:${target[3]?.uri}`);
		expect(playlist.calls).not.toContain("clear");
	});

	it("iOS при обрезке головы идёт в полную пересборку с pendingSeek, а не remove(0)", () => {
		const existing = [entry(0), entry(1), entry(2)];
		const playlist = playablePlaylist(existing, 1);
		const target = [entry(1), entry(2), entry(3)];
		const result = applyAudioWindow({
			playlist,
			existing,
			target,
			currentSlot: 0,
			loopMode: "none",
			desiredPlaying: true,
			isIOS: true,
			currentTime: 42,
		});
		expect(result.rebuilt).toBe(true);
		expect(playlist.calls).toContain("clear");
		expect(playlist.calls).not.toContain("remove:0");
		expect(result.pendingSeek).toEqual({
			mediaId: 2,
			position: 42,
			play: true,
		});
	});

	it("Android при обрезке головы остаётся инкрементальным", () => {
		const existing = [entry(0), entry(1), entry(2)];
		const playlist = playablePlaylist(existing, 1);
		const target = [entry(1), entry(2), entry(3)];
		const result = applyAudioWindow({
			playlist,
			existing,
			target,
			currentSlot: 0,
			loopMode: "none",
			desiredPlaying: true,
			isIOS: false,
			currentTime: 42,
		});
		expect(result.rebuilt).toBe(false);
		expect(playlist.calls).toContain("remove:0");
		expect(result.pendingSeek).toBeNull();
	});

	it("смена текущего трека на другой слот — полная пересборка", () => {
		const existing = [entry(0), entry(1), entry(2)];
		const playlist = playablePlaylist(existing, 1);
		const target = [entry(3), entry(4), entry(5)];
		const result = applyAudioWindow({
			playlist,
			existing,
			target,
			currentSlot: 1,
			loopMode: "none",
			desiredPlaying: false,
			seekPosition: 15,
		});
		expect(result.rebuilt).toBe(true);
		expect(result.pendingSeek).toEqual({
			mediaId: 5,
			position: 15,
			play: false,
		});
		expect(playlist.calls).toContain("skipTo:1");
	});

	it("forceReload всегда пересобирает, даже при том же текущем", () => {
		const existing = [entry(0), entry(1)];
		const playlist = playablePlaylist(existing, 1);
		const target = [entry(0), entry(1)];
		const result = applyAudioWindow({
			playlist,
			existing,
			target,
			currentSlot: 1,
			loopMode: "none",
			desiredPlaying: true,
			forceReload: true,
		});
		expect(result.rebuilt).toBe(true);
	});

	it("пустое окно останавливает и очищает плейлист", () => {
		const playlist = fakePlaylist();
		const result = applyAudioWindow({
			playlist,
			existing: [],
			target: [],
			currentSlot: 0,
			loopMode: "none",
			desiredPlaying: false,
		});
		expect(result.entries).toEqual([]);
		expect(playlist.calls).toEqual(["pause", "clear"]);
	});
});

describe("playlistSync.resolveWindowEntries", () => {
	beforeEach(() => {
		resetApiConfig();
		configureApi({ baseUrl: "https://h/api" });
		signStreamsMock.mockReset();
	});

	afterEach(() => {
		resetApiConfig();
	});

	it("offline-трек берётся локальным файлом без подписи", async () => {
		signStreamsMock.mockResolvedValue({
			1: { url: STREAM_URL_1, expiresAt: FAR_FUTURE },
			3: { url: STREAM_URL_3, expiresAt: FAR_FUTURE },
		});
		const state = queue([1, 2, 3], 1);
		const result = await resolveWindowEntries({
			state,
			planIndices: [0, 1, 2],
			currentSlot: 1,
			existing: [],
			signedCache: new Map(),
			getDownloadedPath: (id) => (id === 2 ? "file:///tmp/2.mp3" : null),
		});
		expect(signStreamsMock).toHaveBeenCalledWith([1, 3]);
		const current = result.entries[result.currentSlot];
		expect(current?.uri).toBe("file:///tmp/2.mp3");
		expect(current?.isLocal).toBe(true);
	});

	it("cached signature reused переиспользуется без запроса", async () => {
		signStreamsMock.mockResolvedValue({
			2: { url: STREAM_URL_2, expiresAt: FAR_FUTURE },
		});
		const state = queue([1, 2], 0);
		const cache = new Map([
			[1, { url: `https://h${STREAM_URL_1}`, expiresAt: FAR_FUTURE }],
		]);
		const result = await resolveWindowEntries({
			state,
			planIndices: [0, 1],
			currentSlot: 0,
			existing: [],
			signedCache: cache,
			getDownloadedPath: () => null,
		});
		expect(signStreamsMock).toHaveBeenCalledWith([2]);
		expect(result.entries.map((e) => e.media.id)).toEqual([1, 2]);
	});

	it("пропускает не-текущий элемент без подписи и двигает currentSlot", async () => {
		signStreamsMock.mockResolvedValue({
			1: { url: STREAM_URL_1, expiresAt: FAR_FUTURE },
			3: { url: STREAM_URL_3, expiresAt: FAR_FUTURE },
		});
		const state = queue([1, 2, 3], 0);
		const result = await resolveWindowEntries({
			state,
			planIndices: [0, 1, 2],
			currentSlot: 0,
			existing: [],
			signedCache: new Map(),
			getDownloadedPath: () => null,
		});
		expect(result.entries.map((e) => e.media.id)).toEqual([1, 3]);
		expect(result.currentSlot).toBe(0);
		expect(result.entries[result.currentSlot]?.media.id).toBe(1);
	});

	it("бросает, если подписи нет у текущего элемента", async () => {
		signStreamsMock.mockResolvedValue({});
		const state = queue([1, 2], 0);
		await expect(
			resolveWindowEntries({
				state,
				planIndices: [0, 1],
				currentSlot: 0,
				existing: [],
				signedCache: new Map(),
				getDownloadedPath: () => null,
			}),
		).rejects.toThrow("stream sign failed for media 1");
	});

	it("подписывает одним батч-запросом и кладёт в кэш", async () => {
		signStreamsMock.mockResolvedValue({
			1: { url: STREAM_URL_1, expiresAt: FAR_FUTURE },
			2: { url: STREAM_URL_2, expiresAt: FAR_FUTURE },
		});
		const state = queue([1, 2], 0);
		const cache = new Map<number, { url: string; expiresAt: number }>();
		const result = await resolveWindowEntries({
			state,
			planIndices: [0, 1],
			currentSlot: 0,
			existing: [],
			signedCache: cache,
			getDownloadedPath: () => null,
		});
		expect(signStreamsMock).toHaveBeenCalledTimes(1);
		expect(cache.get(1)?.url).toBe(`https://h${STREAM_URL_1}`);
		expect(result.currentSlot).toBe(0);
	});
});

describe("playlistSync renewal and forceSign", () => {
	it("forceSign игнорирует кэш и existing и запрашивает новые подписи", async () => {
		resetApiConfig();
		configureApi({ baseUrl: "https://h/api" });
		signStreamsMock.mockReset();
		signStreamsMock.mockResolvedValue({
			1: { url: "/api/stream/1?fresh=1", expiresAt: FAR_FUTURE },
		});
		const state = queue([1], 0);
		const cache = new Map([
			[1, { url: "https://h/old", expiresAt: FAR_FUTURE }],
		]);
		const existing: AudioWindowEntry[] = [
			{
				queueIndex: 0,
				media: media(1),
				uri: "https://h/old-existing",
				isLocal: false,
				expiresAt: FAR_FUTURE,
			},
		];
		const result = await resolveWindowEntries({
			state,
			planIndices: [0],
			currentSlot: 0,
			existing,
			signedCache: cache,
			getDownloadedPath: () => null,
			forceSign: true,
		});
		expect(signStreamsMock).toHaveBeenCalledWith([1]);
		expect(result.entries[0]?.uri).toBe("https://h/api/stream/1?fresh=1");
		expect(cache.get(1)?.url).toBe("https://h/api/stream/1?fresh=1");
	});

	it("nextWindowRenewalMs считает запас только для не-текущих сетевых треков", () => {
		const nowMs = 1_000_000_000_000;
		const nowSec = Math.floor(nowMs / 1000);
		const entries: AudioWindowEntry[] = [
			{
				queueIndex: 0,
				media: media(1),
				uri: "https://h/api/stream/1",
				isLocal: false,
				expiresAt: nowSec + 60,
			},
			{
				queueIndex: 1,
				media: media(2),
				uri: "https://h/api/stream/2",
				isLocal: false,
				expiresAt: nowSec + 3600,
			},
			{
				queueIndex: 2,
				media: media(3),
				uri: "file:///tmp/3.mp3",
				isLocal: true,
				expiresAt: null,
			},
			{
				queueIndex: 3,
				media: media(4),
				uri: "https://h/api/stream/4",
				isLocal: false,
				expiresAt: nowSec + 1200,
			},
		];
		// Текущий id=1 игнорируется; у id=2 остаток 3600-600=3000с,
		// у id=4 — 1200-600=600с; выбирается ближайший.
		expect(nextWindowRenewalMs(entries, 1, nowMs)).toBe(600_000);
		// Если все подписи истекли — не чаще раза в секунду.
		expect(nextWindowRenewalMs(entries, 1, (nowSec + 5000) * 1000)).toBe(1000);
		// Только текущий/local — таймер не нужен.
		const currentAndLocal = [...entries.slice(0, 1), ...entries.slice(2, 3)];
		expect(nextWindowRenewalMs(currentAndLocal, 1, nowMs)).toBeNull();
	});
});
