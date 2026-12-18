import { MantineProvider } from "@mantine/core";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Media } from "../../core/media";
import { DownloadMediaButton } from "./DownloadMediaButton";

function jsonResponse(body: unknown, status = 200): Response {
	return new Response(JSON.stringify(body), {
		status,
		headers: { "Content-Type": "application/json" },
	});
}

function media(): Media {
	return {
		id: 7,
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

afterEach(() => {
	vi.restoreAllMocks();
	vi.unstubAllGlobals();
});

describe("DownloadMediaButton", () => {
	it("получает signed URL через stream-sign и кликает по ссылке с download", async () => {
		const fetchMock = vi.fn().mockResolvedValue(
			jsonResponse({
				data: {
					items: [
						{
							media_id: 7,
							url: "/api/stream/7?ok=1",
							expires_at: 9999999999,
						},
					],
				},
			}),
		);
		vi.stubGlobal("fetch", fetchMock);
		const clicked: HTMLAnchorElement[] = [];
		vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
			this: HTMLAnchorElement,
		) {
			clicked.push(this);
		});

		render(
			<MantineProvider>
				<DownloadMediaButton media={media()} label="Скачать" />
			</MantineProvider>,
		);
		fireEvent.click(screen.getByRole("button", { name: "Скачать" }));

		await waitFor(() => {
			expect(fetchMock).toHaveBeenCalled();
		});
		await waitFor(() => {
			expect(clicked).toHaveLength(1);
		});
		expect(fetchMock.mock.calls[0]?.[0]).toBe("/api/media/stream-sign");
		expect(clicked[0]?.getAttribute("href")).toBe("/api/stream/7?ok=1");
		expect(clicked[0]?.getAttribute("download")).toBe("Movie.mp4");
	});

	it("при ошибке подписи не кликает по ссылке", async () => {
		vi.stubGlobal(
			"fetch",
			vi.fn().mockResolvedValue(jsonResponse({ error: "nope" }, 500)),
		);
		const clickSpy = vi
			.spyOn(HTMLAnchorElement.prototype, "click")
			.mockImplementation(() => undefined);

		render(
			<MantineProvider>
				<DownloadMediaButton media={media()} label="Скачать" />
			</MantineProvider>,
		);
		fireEvent.click(screen.getByRole("button", { name: "Скачать" }));

		await waitFor(() => {
			expect(clickSpy).not.toHaveBeenCalled();
		});
	});
});
