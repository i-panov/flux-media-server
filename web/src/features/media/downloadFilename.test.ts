import { describe, expect, it } from "vitest";
import type { Media } from "../../core/media";
import { downloadFilename } from "./downloadFilename";

function media(overrides: Partial<Media> = {}): Media {
	return {
		id: 7,
		title: "Название",
		filename: "",
		year: 2026,
		description: "",
		type: "video",
		artists: [],
		album: "",
		genre: "",
		duration: 120,
		width: 1920,
		height: 1080,
		file_size: 100,
		thumbnail_url: "",
		cover_url: "",
		view_count: 0,
		created_at: "2026-01-01T00:00:00Z",
		source_url: "",
		...overrides,
	};
}

describe("downloadFilename", () => {
	it("берёт filename с расширением как есть", () => {
		expect(downloadFilename(media({ filename: "film.mkv" }))).toBe("film.mkv");
	});

	it("fallback: title + расширение по типу", () => {
		expect(downloadFilename(media())).toBe("Название.mp4");
		expect(downloadFilename(media({ type: "audio" }))).toBe("Название.mp3");
		expect(downloadFilename(media({ filename: "  ", title: "a/b:c" }))).toBe(
			"a_b_c.mp4",
		);
	});

	it("не дублирует существующее расширение в title", () => {
		expect(downloadFilename(media({ title: "clip.webm" }))).toBe("clip.webm");
	});

	it("пустой title заменяется на media-<id> с расширением", () => {
		expect(downloadFilename(media({ title: "  ", type: "image" }))).toBe(
			"media-7.jpg",
		);
	});
});
