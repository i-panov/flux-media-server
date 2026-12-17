import type { AudioQueueState, Media } from "@flux/shared";
import { describe, expect, it } from "vitest";
import { extendPlaylistWindow, planPlaylistWindow } from "./playlistWindow";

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

const base = {
	shuffle: false,
	repeat: "off" as const,
	played: new Set([0]),
};

describe("playlistWindow", () => {
	it("середина очереди: [prev, current, next1, next2]", () => {
		const plan = planPlaylistWindow(queue([1, 2, 3, 4, 5], 2), {
			...base,
			played: new Set([2]),
		});
		expect(plan.indices).toEqual([1, 2, 3, 4]);
		expect(plan.currentSlot).toBe(1);
	});

	it("начало очереди без prev: [current, next1, next2]", () => {
		const plan = planPlaylistWindow(queue([1, 2, 3, 4], 0), base);
		expect(plan.indices).toEqual([0, 1, 2]);
		expect(plan.currentSlot).toBe(0);
	});

	it("конец очереди: хвост короче, без выдуманных треков", () => {
		const plan = planPlaylistWindow(queue([1, 2, 3], 2), {
			...base,
			played: new Set([2]),
		});
		expect(plan.indices).toEqual([1, 2]);
		expect(plan.currentSlot).toBe(1);
	});

	it("repeat all замыкает хвост", () => {
		const plan = planPlaylistWindow(queue([1, 2, 3], 2), {
			...base,
			repeat: "all",
			played: new Set([2]),
		});
		expect(plan.indices).toEqual([2, 0, 1]);
	});

	it("скрывает prev, если он совпал с next (маленькая очередь)", () => {
		const plan = planPlaylistWindow(queue([1, 2], 1), {
			...base,
			repeat: "all",
			played: new Set([1]),
			previousIndex: 0,
		});
		expect(plan.indices).toEqual([1, 0]);
		expect(plan.currentSlot).toBe(0);
	});

	it("extend сохраняет уже запланированный future при shuffle", () => {
		// Окно было [prev=0, current=1, next1=4, next2=3]; native перешёл на 4.
		const window = [0, 1, 4, 3];
		const state = queue([1, 2, 3, 4, 5], 4);
		const plan = extendPlaylistWindow(window, state, {
			shuffle: true,
			repeat: "off",
			played: new Set([0, 1]),
			previousIndex: 1,
			random: () => 0,
		});
		expect(plan.indices.slice(0, 3)).toEqual([1, 4, 3]);
		expect(plan.indices).toHaveLength(4);
		expect(plan.currentSlot).toBe(1);
	});
});
