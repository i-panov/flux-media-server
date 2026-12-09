import type { Lyrics } from "@flux/shared";
import { describe, expect, it } from "vitest";
import {
	hasCacheableLyrics,
	LYRICS_CACHE_SCHEMA_VERSION,
	lyricsCacheKey,
	parseLyricsCache,
	serializeLyricsCache,
} from "./lyricsCache";

function lyrics(overrides: Partial<Lyrics> = {}): Lyrics {
	return {
		id: 1,
		media_id: 7,
		lyrics_text: "Первая строка",
		translation: "First line",
		sync_data: "",
		source: "manual",
		created_at: "2026-01-01T00:00:00Z",
		updated_at: "2026-01-01T00:00:00Z",
		...overrides,
	};
}

describe("lyricsCacheKey", () => {
	it("уникален для mediaId", () => {
		expect(lyricsCacheKey(7)).toBe("flux.lyrics.7");
		expect(lyricsCacheKey(7)).not.toBe(lyricsCacheKey(8));
	});
});

describe("serialize/parse", () => {
	it("восстанавливает запись без потерь", () => {
		const original = lyrics();
		const restored = parseLyricsCache(serializeLyricsCache(original));
		expect(restored).toEqual(original);
	});

	it("пишет версию схемы", () => {
		const raw = JSON.parse(serializeLyricsCache(lyrics())) as {
			version: number;
		};
		expect(raw.version).toBe(LYRICS_CACHE_SCHEMA_VERSION);
	});

	it("битый JSON и чужая версия — null", () => {
		expect(parseLyricsCache("{")).toBeNull();
		expect(parseLyricsCache("")).toBeNull();
		expect(parseLyricsCache(null)).toBeNull();
		expect(
			parseLyricsCache(
				JSON.stringify({
					version: LYRICS_CACHE_SCHEMA_VERSION + 1,
					lyrics: lyrics(),
				}),
			),
		).toBeNull();
	});

	it("невалидная запись — null", () => {
		expect(
			parseLyricsCache(
				JSON.stringify({
					version: LYRICS_CACHE_SCHEMA_VERSION,
					lyrics: { id: 1 },
				}),
			),
		).toBeNull();
	});
});

describe("hasCacheableLyrics", () => {
	it("пустые тексты не кешируются", () => {
		expect(hasCacheableLyrics(null)).toBe(false);
		expect(
			hasCacheableLyrics(
				lyrics({ lyrics_text: "", translation: "", sync_data: "" }),
			),
		).toBe(false);
	});

	it("любое содержимое кешируется", () => {
		expect(hasCacheableLyrics(lyrics())).toBe(true);
		expect(
			hasCacheableLyrics(lyrics({ lyrics_text: "", translation: "Only" })),
		).toBe(true);
		expect(
			hasCacheableLyrics(
				lyrics({ lyrics_text: "", translation: "", sync_data: "[00:01.00]x" }),
			),
		).toBe(true);
	});
});
