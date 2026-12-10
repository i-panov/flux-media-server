import { describe, expect, it } from "vitest";
import { tvRemoteAction } from "./tvRemoteAction";

describe("tvRemoteAction", () => {
	it("playPause и longPlayPause переключают воспроизведение", () => {
		expect(tvRemoteAction("playPause", true)).toEqual({ type: "toggle" });
		expect(tvRemoteAction("longPlayPause", false)).toEqual({ type: "toggle" });
	});

	it("раздельные play/pause из KEYCODE_MEDIA_PLAY/PAUSE обрабатываются", () => {
		// Иначе пульт с раздельными кнопками молчит: tvos шлёт "play"/"pause",
		// а не "playPause".
		expect(tvRemoteAction("play", false)).toEqual({ type: "play" });
		expect(tvRemoteAction("pause", true)).toEqual({ type: "pause" });
	});

	it("идемпотентность: play во время игры и pause на паузе — no-op", () => {
		expect(tvRemoteAction("play", true)).toBeNull();
		expect(tvRemoteAction("pause", false)).toBeNull();
	});

	it("D-pad и медиа-seek дают нужные дельты", () => {
		expect(tvRemoteAction("left", true)).toEqual({ type: "seek", delta: -10 });
		expect(tvRemoteAction("right", true)).toEqual({ type: "seek", delta: 10 });
		expect(tvRemoteAction("rewind", true)).toEqual({
			type: "seek",
			delta: -30,
		});
		expect(tvRemoteAction("fastForward", true)).toEqual({
			type: "seek",
			delta: 30,
		});
	});

	it("неизвестные события игнорируются", () => {
		expect(tvRemoteAction("select", true)).toBeNull();
		expect(tvRemoteAction("menu", false)).toBeNull();
	});
});
