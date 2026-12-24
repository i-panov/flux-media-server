import type { Media } from "@flux/shared";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { saveMediaFile } from "./saveMediaFile";

const mocks = vi.hoisted(() => ({
	apiFetch: vi.fn(),
	alert: vi.fn(),
	platform: { OS: "android" },
	authSource: vi.fn(),
	isAvailableAsync: vi.fn(),
	shareAsync: vi.fn(),
	makeDirectoryAsync: vi.fn(),
	downloadAsync: vi.fn(),
	deleteAsync: vi.fn(),
}));

vi.mock("@flux/shared", () => ({ apiFetch: mocks.apiFetch }));
vi.mock("react-native", () => ({
	Alert: { alert: mocks.alert },
	Platform: mocks.platform,
}));
vi.mock("expo-file-system/legacy", () => ({
	cacheDirectory: "file:///cache/",
	makeDirectoryAsync: mocks.makeDirectoryAsync,
	downloadAsync: mocks.downloadAsync,
	deleteAsync: mocks.deleteAsync,
}));
vi.mock("expo-sharing", () => ({
	isAvailableAsync: mocks.isAvailableAsync,
	shareAsync: mocks.shareAsync,
}));
vi.mock("../media/source", () => ({
	authSource: mocks.authSource,
	streamPath: (id: number) => `/media/${id}/stream`,
}));
vi.mock("../i18n", () => ({
	t: (key: string) => key,
}));

function media(id = 7): Media {
	return {
		id,
		title: "Movie",
		filename: "Movie.mp4",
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
	};
}

beforeEach(() => {
	mocks.platform.OS = "android";
	mocks.apiFetch.mockReset().mockResolvedValue({});
	mocks.alert.mockReset();
	mocks.authSource.mockReset().mockResolvedValue({
		uri: "https://s/api/media/7/stream",
		headers: { Authorization: "Bearer token" },
	});
	mocks.isAvailableAsync.mockReset().mockResolvedValue(true);
	mocks.shareAsync.mockReset().mockResolvedValue(undefined);
	mocks.makeDirectoryAsync.mockReset().mockResolvedValue(undefined);
	mocks.downloadAsync.mockReset().mockResolvedValue({ status: 200 });
	mocks.deleteAsync.mockReset().mockResolvedValue(undefined);
});

afterEach(() => {
	vi.clearAllMocks();
});

describe("saveMediaFile", () => {
	it("обновляет сессию, скачивает оригинал и открывает share sheet", async () => {
		await expect(saveMediaFile(media())).resolves.toBe(true);
		expect(mocks.apiFetch).toHaveBeenCalledWith("/auth/me");
		expect(mocks.authSource).toHaveBeenCalledWith("/media/7/stream");
		expect(mocks.downloadAsync).toHaveBeenCalledWith(
			"https://s/api/media/7/stream",
			expect.stringContaining("Movie.mp4"),
			{ headers: { Authorization: "Bearer token" } },
		);
		expect(mocks.shareAsync).toHaveBeenCalledWith(
			expect.stringContaining("Movie.mp4"),
			expect.objectContaining({ mimeType: "video/*" }),
		);
		expect(mocks.deleteAsync).toHaveBeenCalledWith(
			expect.stringContaining("flux-save/"),
			{ idempotent: true },
		);
		expect(mocks.alert).not.toHaveBeenCalled();
	});

	it("не отдаёт в share sheet тело HTTP-ошибки", async () => {
		mocks.downloadAsync.mockResolvedValue({ status: 404 });
		await expect(saveMediaFile(media())).resolves.toBe(false);
		expect(mocks.shareAsync).not.toHaveBeenCalled();
		expect(mocks.alert).toHaveBeenCalledWith("common.error", "media.saveError");
		expect(mocks.deleteAsync).toHaveBeenCalled();
	});

	it("ловит ошибку authSource и не оставляет in-flight блокировку", async () => {
		mocks.authSource.mockRejectedValueOnce(new Error("secure store"));
		await saveMediaFile(media());
		expect(mocks.alert).toHaveBeenCalledWith("common.error", "media.saveError");
		await saveMediaFile(media());
		expect(mocks.shareAsync).toHaveBeenCalled();
	});

	it("на iOS не передаёт mimeType в share sheet", async () => {
		mocks.platform.OS = "ios";
		await saveMediaFile(media());
		expect(mocks.shareAsync).toHaveBeenCalledWith(
			expect.stringContaining("Movie.mp4"),
			{ dialogTitle: "media.saveFile" },
		);
	});

	it("не запускает параллельное скачивание того же media", async () => {
		let resolveDownload: ((value: { status: number }) => void) | undefined;
		mocks.downloadAsync.mockReturnValue(
			new Promise((resolve) => {
				resolveDownload = resolve;
			}),
		);
		const first = saveMediaFile(media());
		const second = saveMediaFile(media());
		await vi.waitFor(() => {
			expect(mocks.downloadAsync).toHaveBeenCalledTimes(1);
		});
		resolveDownload?.({ status: 200 });
		await Promise.all([first, second]);
	});
});
