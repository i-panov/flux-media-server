import { describe, expect, it } from "vitest";
import { shouldPauseOnToggle } from "./audioPlaybackPolicy";

function toggleState(overrides: {
	playing?: boolean;
	loading?: boolean;
	buffering?: boolean;
	desiredPlaying?: boolean;
}) {
	return {
		playing: false,
		loading: false,
		buffering: false,
		desiredPlaying: false,
		...overrides,
	};
}

describe("audio playback toggle policy", () => {
	it("после внешней паузы один тап play не превращается в no-op", () => {
		// desired остался true с момента старта, но нативный плеер уже
		// поставлен на паузу шторкой/наушниками — тап должен играть.
		expect(shouldPauseOnToggle(toggleState({ desiredPlaying: true }))).toBe(
			false,
		);
	});

	it("играющий трек ставится на паузу", () => {
		expect(shouldPauseOnToggle(toggleState({ playing: true }))).toBe(true);
	});

	it("повторный тап во время загрузки отменяет намерение", () => {
		expect(
			shouldPauseOnToggle(toggleState({ loading: true, desiredPlaying: true })),
		).toBe(true);
	});

	it("первый play во время загрузки не превращается в паузу", () => {
		// Пользователь нажал play, пока источник ещё грузится: это не отмена
		// намерения, а его установка. In-flight apply прочитает desired из ref.
		expect(
			shouldPauseOnToggle(
				toggleState({ loading: true, desiredPlaying: false }),
			),
		).toBe(false);
	});

	it("буферизация запрошенного воспроизведения тоже пауза", () => {
		expect(
			shouldPauseOnToggle(
				toggleState({ buffering: true, desiredPlaying: true }),
			),
		).toBe(true);
	});

	it("буферизация без намерения играть не блокирует play", () => {
		expect(shouldPauseOnToggle(toggleState({ buffering: true }))).toBe(false);
	});
});
