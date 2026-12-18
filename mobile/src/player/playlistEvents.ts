import {
	type AudioQueueState,
	pickNextIndex,
	type RepeatMode,
	selectIndex,
} from "@flux/shared";
import { playedAfterAdvance } from "./playlistRuntime";
import type { AudioWindowEntry } from "./playlistSync";

// Чистая логика реакций на события нативного плейлиста: hook только
// применяет решение к ref/state, а тесты проверяют переходы без натива.

export interface TrackAdvance {
	readonly nextState: AudioQueueState;
	readonly nextPlayed: Set<number>;
	readonly historyWasPushed: boolean;
}

// Нативный автопереход currentIndex previous->current: JS-очередь должна
// догнать натив. Возвращает null, если переход уже отражён в очереди
// (например, select() успел обновить index раньше события).
export function advanceFromTrackChanged(args: {
	readonly state: AudioQueueState;
	readonly played: ReadonlySet<number>;
	readonly existing: readonly AudioWindowEntry[];
	readonly previousIndex: number;
	readonly currentIndex: number;
}): TrackAdvance | null {
	const { state, played, existing, previousIndex, currentIndex } = args;
	const oldEntry = existing[previousIndex];
	const newEntry = existing[currentIndex];
	if (oldEntry === undefined || newEntry === undefined) {
		return null;
	}
	let nextIndex = newEntry.queueIndex;
	if (state.items[nextIndex]?.id !== newEntry.media.id) {
		const found = state.items.findIndex(
			(item) => item.id === newEntry.media.id,
		);
		if (found < 0) {
			return null;
		}
		nextIndex = found;
	}
	if (nextIndex === state.index) {
		return null;
	}
	return {
		nextState: selectIndex(state, nextIndex),
		nextPlayed: playedAfterAdvance(played, nextIndex, state.items.length),
		// Назад (previous) историю не пушим: её снимает сам controls.
		historyWasPushed: currentIndex > previousIndex,
	};
}

export type FinishDecision =
	| { readonly kind: "restart"; readonly play: boolean }
	| {
			readonly kind: "advance";
			readonly nextState: AudioQueueState;
			readonly nextPlayed: Set<number>;
	  }
	| { readonly kind: "stop" };

// Решение по didJustFinish в конце окна: repeat one перезапускает,
// repeat all выбирает следующий по pickNextIndex (или перезапускает
// единственный трек), off — пауза на текущем.
export function decideFinish(args: {
	readonly state: AudioQueueState;
	readonly repeat: RepeatMode;
	readonly played: ReadonlySet<number>;
	readonly shuffle: boolean;
	readonly desiredPlaying: boolean;
}): FinishDecision {
	const { state, repeat, played, shuffle, desiredPlaying } = args;
	if (state.items.length === 0) {
		return { kind: "stop" };
	}
	if (repeat === "one") {
		return { kind: "restart", play: desiredPlaying };
	}
	if (repeat === "all") {
		const target = pickNextIndex(state, { shuffle, repeat, played });
		if (target !== null && target !== state.index) {
			return {
				kind: "advance",
				nextState: selectIndex(state, target),
				nextPlayed: playedAfterAdvance(played, target, state.items.length),
			};
		}
		return { kind: "restart", play: true };
	}
	return { kind: "stop" };
}

// Внешняя пауза (lock screen/наушники/шторка): выравниваем намерение
// playing, чтобы следующий syncWindow не возобновил воспроизведение.
export function shouldSyncExternalPause(args: {
	readonly playing: boolean | undefined;
	readonly isBuffering: boolean | undefined;
	readonly isLoaded: boolean | undefined;
	readonly desiredPlaying: boolean;
	readonly syncing: number;
	readonly pendingSeek: boolean;
	readonly sincePlayIntentMs: number;
	readonly graceMs: number;
}): boolean {
	return (
		args.playing === false &&
		args.desiredPlaying &&
		args.syncing === 0 &&
		!args.pendingSeek &&
		args.isBuffering !== true &&
		args.isLoaded !== false &&
		args.sincePlayIntentMs > args.graceMs
	);
}

// trackChanged: вперёд — пушим предыдущий индекс (если controls уже не
// сделал это), назад — снимаем запись истории, если она указывает на новый.
export function updateHistoryForTrackChange(args: {
	readonly history: number[];
	readonly stateIndex: number;
	readonly nextIndex: number;
	readonly previousIndex: number;
	readonly currentIndex: number;
	readonly historyWasPushed: boolean;
}): void {
	if (args.currentIndex < args.previousIndex) {
		if (args.history.at(-1) === args.nextIndex) {
			args.history.pop();
		}
		return;
	}
	if (args.historyWasPushed && args.history.at(-1) !== args.stateIndex) {
		if (args.history.length >= 50) {
			args.history.shift();
		}
		args.history.push(args.stateIndex);
	}
}
