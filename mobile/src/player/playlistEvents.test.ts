import type { AudioQueueState, Media } from "@flux/shared";
import { describe, expect, it } from "vitest";
import { advanceFromTrackChanged, decideFinish } from "./playlistEvents";
import type { AudioWindowEntry } from "./playlistSync";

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

function entry(queueIndex: number): AudioWindowEntry {
	return {
		queueIndex,
		media: media(queueIndex + 1),
		uri: `https://h/api/stream/${queueIndex + 1}?sig=x`,
		isLocal: false,
		expiresAt: 9999999999,
	};
}

describe("playlistEvents.advanceFromTrackChanged", () => {
	it("нативный автопереход вперёд двигает JS-очередь и played", () => {
		const state = queue([1, 2, 3, 4], 1);
		const result = advanceFromTrackChanged({
			state,
			played: new Set([1]),
			existing: [entry(0), entry(1), entry(2), entry(3)],
			previousIndex: 1,
			currentIndex: 2,
		});
		expect(result?.nextState.index).toBe(2);
		expect(result?.nextPlayed).toEqual(new Set([1, 2]));
		expect(result?.historyWasPushed).toBe(true);
	});

	it("переход назад (previous) историю не пушит", () => {
		const state = queue([1, 2, 3, 4], 2);
		const result = advanceFromTrackChanged({
			state,
			played: new Set([2]),
			existing: [entry(1), entry(2), entry(3)],
			previousIndex: 1,
			currentIndex: 0,
		});
		expect(result?.nextState.index).toBe(1);
		expect(result?.historyWasPushed).toBe(false);
	});

	it("уже отражённый переход возвращает null", () => {
		const state = queue([1, 2, 3], 2);
		const result = advanceFromTrackChanged({
			state,
			played: new Set([2]),
			existing: [entry(0), entry(1), entry(2)],
			previousIndex: 1,
			currentIndex: 2,
		});
		expect(result).toBeNull();
	});

	it("слоты вне окна игнорируются", () => {
		const result = advanceFromTrackChanged({
			state: queue([1, 2], 0),
			played: new Set([0]),
			existing: [entry(0)],
			previousIndex: 5,
			currentIndex: 6,
		});
		expect(result).toBeNull();
	});
});

describe("playlistEvents.decideFinish", () => {
	it("repeat off в конце окна — stop", () => {
		const decision = decideFinish({
			state: queue([1, 2, 3], 2),
			repeat: "off",
			played: new Set([2]),
			shuffle: false,
			desiredPlaying: true,
		});
		expect(decision).toEqual({ kind: "stop" });
	});

	it("repeat one — restart с сохранением намерения играть", () => {
		const decision = decideFinish({
			state: queue([1, 2, 3], 1),
			repeat: "one",
			played: new Set([1]),
			shuffle: false,
			desiredPlaying: true,
		});
		expect(decision).toEqual({ kind: "restart", play: true });
	});

	it("repeat all выбирает следующий трек", () => {
		const decision = decideFinish({
			state: queue([1, 2, 3], 2),
			repeat: "all",
			played: new Set([2]),
			shuffle: false,
			desiredPlaying: true,
		});
		expect(decision.kind).toBe("advance");
		if (decision.kind === "advance") {
			expect(decision.nextState.index).toBe(0);
			expect(decision.nextPlayed.has(0)).toBe(true);
		}
	});

	it("repeat all с единственным треком — restart", () => {
		const decision = decideFinish({
			state: queue([1], 0),
			repeat: "all",
			played: new Set([0]),
			shuffle: false,
			desiredPlaying: true,
		});
		expect(decision).toEqual({ kind: "restart", play: true });
	});

	it("shuffle при repeat all не возвращает текущий", () => {
		const decision = decideFinish({
			state: queue([1, 2, 3], 1),
			repeat: "all",
			played: new Set([1]),
			shuffle: true,
			desiredPlaying: true,
		});
		if (decision.kind === "advance") {
			expect(decision.nextState.index).not.toBe(1);
		} else {
			throw new Error(`ожидался advance, получено ${decision.kind}`);
		}
	});

	it("пустая очередь — stop", () => {
		const decision = decideFinish({
			state: queue([], 0),
			repeat: "all",
			played: new Set(),
			shuffle: false,
			desiredPlaying: false,
		});
		expect(decision).toEqual({ kind: "stop" });
	});
});
