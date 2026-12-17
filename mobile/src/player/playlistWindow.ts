import {
	type AudioQueueState,
	pickNextIndex,
	type RepeatMode,
	selectIndex,
} from "@flux/shared";

// Планирование окна нативного AudioPlaylist: [prev?, current, next1, next2].
// Каноническая очередь, played-history и shuffle остаются в JS; нативный
// плейлист получает только материализованное окно вокруг текущего трека.
export interface PlaylistWindowOptions {
	readonly shuffle: boolean;
	readonly repeat: RepeatMode;
	readonly played: ReadonlySet<number>;
	readonly previousIndex?: number | null;
	readonly random?: () => number;
}

export interface PlaylistWindowPlan {
	readonly indices: number[];
	readonly currentSlot: number;
}

function validIndex(
	index: number | null | undefined,
	length: number,
): index is number {
	return (
		typeof index === "number" &&
		Number.isInteger(index) &&
		index >= 0 &&
		index < length
	);
}

function previousIndexFor(
	state: AudioQueueState,
	options: PlaylistWindowOptions,
): number | null {
	const length = state.items.length;
	if (length <= 1) {
		return null;
	}
	const hinted = options.previousIndex;
	if (validIndex(hinted, length) && hinted !== state.index) {
		return hinted;
	}
	if (options.shuffle) {
		return null;
	}
	if (state.index > 0) {
		return state.index - 1;
	}
	return options.repeat === "all" ? length - 1 : null;
}

function nextIndicesFrom(
	state: AudioQueueState,
	count: number,
	options: PlaylistWindowOptions,
	seedPlayed: ReadonlySet<number> = options.played,
): number[] {
	const result: number[] = [];
	let current = state;
	let played = new Set(seedPlayed);
	for (let i = 0; i < count; i += 1) {
		const target = pickNextIndex(current, {
			shuffle: options.shuffle,
			repeat: options.repeat,
			played,
			...(options.random === undefined ? {} : { random: options.random }),
		});
		if (target === null || target === current.index) {
			break;
		}
		played =
			played.size >= state.items.length
				? new Set([target])
				: new Set(played).add(target);
		current = selectIndex(current, target);
		result.push(target);
	}
	return result;
}

function assembleWindow(
	state: AudioQueueState,
	options: PlaylistWindowOptions,
	future: readonly number[],
): PlaylistWindowPlan {
	const length = state.items.length;
	if (length === 0) {
		return { indices: [], currentSlot: 0 };
	}
	let prev = previousIndexFor(state, options);
	const seen = new Set<number>([state.index]);
	const tail: number[] = [];
	for (const index of future) {
		if (validIndex(index, length) && !seen.has(index)) {
			seen.add(index);
			tail.push(index);
		}
		if (tail.length === 2) {
			break;
		}
	}
	const missing = Math.max(0, 2 - tail.length);
	let nexts: number[] = [];
	if (missing > 0) {
		const last =
			tail.length > 0 ? (tail[tail.length - 1] ?? state.index) : state.index;
		const seed = new Set(options.played);
		for (const index of tail) {
			seed.add(index);
		}
		nexts = nextIndicesFrom(selectIndex(state, last), missing, options, seed);
	}
	const allTail = [...tail];
	for (const index of nexts) {
		if (!seen.has(index)) {
			seen.add(index);
			allTail.push(index);
		}
	}
	// Дубли в окне усложняют сопоставление событий trackChanged: prev
	// уступает место next, если совпал с ним (маленькая очередь/цикл).
	if (prev !== null && allTail.includes(prev)) {
		prev = null;
	}
	const indices = [...(prev === null ? [] : [prev]), state.index, ...allTail];
	return { indices, currentSlot: prev === null ? 0 : 1 };
}

// Свежее окно вокруг текущего трека (старт, выбор, смена режимов/очереди).
export function planPlaylistWindow(
	state: AudioQueueState,
	options: PlaylistWindowOptions,
): PlaylistWindowPlan {
	if (state.items.length === 0) {
		return { indices: [], currentSlot: 0 };
	}
	return assembleWindow(state, options, []);
}

// Скользящее окно при естественном переходе: сохраняем уже запланированные
// next-треки (важно для shuffle) и досчитываем только недостающий хвост.
export function extendPlaylistWindow(
	existingIndices: readonly number[],
	state: AudioQueueState,
	options: PlaylistWindowOptions,
): PlaylistWindowPlan {
	const length = state.items.length;
	if (length === 0) {
		return { indices: [], currentSlot: 0 };
	}
	const pos = existingIndices.indexOf(state.index);
	if (pos < 0) {
		return planPlaylistWindow(state, options);
	}
	const future = existingIndices.slice(pos + 1);
	return assembleWindow(state, options, future);
}
