import {
	emptyQueue,
	enqueueItems,
	type Media,
	movePlayedIndices,
	moveTrack,
	pickNextIndex,
	pickPreviousIndex,
	type RepeatMode,
	removeTrack,
	selectIndex,
	startQueue,
} from "@flux/shared";
import { useCallback, useMemo } from "react";
import { shouldPauseOnToggle } from "./audioPlaybackPolicy";
import {
	type AudioPlaylistControls,
	type AudioPlaylistPlayerOptions,
	isNearEnd,
	type PlaylistRuntime,
	playedAfterAdvance,
} from "./playlistRuntime";

const MAX_AUDIO_QUEUE_ITEMS = 500;

export type SyncWindowOptions = {
	preserveFuture?: boolean;
	forceReload?: boolean;
	seekPosition?: number;
	playAfter?: boolean;
};

interface ControlsOptions {
	readonly runtime: PlaylistRuntime;
	readonly options: AudioPlaylistPlayerOptions;
	readonly failed: boolean;
	readonly loading: boolean;
	readonly syncWindow: (syncOptions?: SyncWindowOptions) => Promise<void>;
	readonly retryPlayback: () => Promise<void>;
}

// eslint-disable-next-line max-lines-per-function -- контроллер транспорта и редактирования очереди завязан на один runtime.
export function useAudioPlaylistControls({
	runtime,
	options,
	failed,
	loading,
	syncWindow,
	retryPlayback,
}: ControlsOptions): AudioPlaylistControls {
	const { playlist } = runtime;
	const wasPlaying = useCallback(() => {
		const status = runtime.statusRef.current;
		return shouldPauseOnToggle({
			playing: playlist.playing,
			loading: status.isLoaded === false,
			buffering: status.isBuffering,
			desiredPlaying: runtime.desiredPlayingRef.current,
		});
	}, [playlist, runtime]);

	const nativeSlotFor = useCallback(
		(media: Media, queueIndex: number): number | null => {
			const existing = runtime.windowRef.current;
			// Слот ищем по индексу очереди, а не только по media.id: один
			// трек может стоять в очереди несколько раз.
			const byIndex = existing.findIndex(
				(entry) =>
					entry.queueIndex === queueIndex && entry.media.id === media.id,
			);
			return byIndex >= 0 ? byIndex : null;
		},
		[runtime],
	);

	const playQueue = useCallback(
		(items: Media[], startIndex = 0) => {
			if (items.length === 0) {
				return;
			}
			options.markUserAction();
			runtime.clearHistory();
			const capped =
				items.length > MAX_AUDIO_QUEUE_ITEMS
					? items.slice(0, MAX_AUDIO_QUEUE_ITEMS)
					: items;
			const next = startQueue(
				capped,
				Math.min(startIndex, Math.max(capped.length - 1, 0)),
			);
			runtime.setQueue(next);
			runtime.setPlayed(new Set([next.index]));
			runtime.setDesired(true);
			runtime.setFailed(false);
		},
		[options, runtime],
	);

	const restoreQueue = useCallback(
		(items: Media[], startIndex = 0) => {
			if (items.length === 0) {
				return;
			}
			options.markUserAction();
			runtime.clearHistory();
			const capped =
				items.length > MAX_AUDIO_QUEUE_ITEMS
					? items.slice(0, MAX_AUDIO_QUEUE_ITEMS)
					: items;
			const next = startQueue(
				capped,
				Math.min(startIndex, Math.max(capped.length - 1, 0)),
			);
			runtime.setQueue(next);
			runtime.setPlayed(new Set([next.index]));
			runtime.setDesired(false);
			runtime.setFailed(false);
		},
		[options, runtime],
	);

	const enqueue = useCallback(
		(media: Media) => {
			if (runtime.queueRef.current.items.length >= MAX_AUDIO_QUEUE_ITEMS) {
				return;
			}
			options.markUserAction();
			const next = enqueueItems(runtime.queueRef.current, [media]);
			runtime.setQueue(next);
		},
		[options, runtime],
	);

	const select = useCallback(
		(index: number) => {
			const state = runtime.queueRef.current;
			if (index === state.index || index < 0 || index >= state.items.length) {
				return;
			}
			options.markUserAction();
			const targetMedia = state.items[index];
			const nativeSlot =
				targetMedia === undefined ? null : nativeSlotFor(targetMedia, index);
			if (
				nativeSlot !== null &&
				playlist.trackCount === runtime.windowRef.current.length
			) {
				runtime.pushHistory(state.index);
				runtime.setDesired(true);
				runtime.setFailed(false);
				playlist.skipTo(nativeSlot);
				playlist.play();
				return;
			}
			runtime.pushHistory(state.index);
			const nextState = selectIndex(state, index);
			runtime.setQueue(nextState);
			runtime.setPlayed(new Set(runtime.playedRef.current).add(index));
			runtime.setDesired(true);
			runtime.setFailed(false);
		},
		[nativeSlotFor, options, playlist, runtime],
	);

	const next = useCallback(() => {
		const state = runtime.queueRef.current;
		const playing = wasPlaying();
		const target = pickNextIndex(state, {
			shuffle: runtime.shuffleRef.current,
			repeat: runtime.repeatRef.current,
			played: runtime.playedRef.current,
		});
		if (target === null) {
			runtime.setDesired(false);
			playlist.pause();
			return;
		}
		options.markUserAction();
		if (target === state.index) {
			runtime.setDesired(playing);
			void (async () => {
				await playlist.seekTo(0).catch(() => undefined);
				if (playing) {
					playlist.play();
				}
			})();
			return;
		}
		const targetMedia = state.items[target];
		const nativeSlot =
			targetMedia === undefined ? null : nativeSlotFor(targetMedia, target);
		if (
			nativeSlot !== null &&
			playlist.trackCount === runtime.windowRef.current.length
		) {
			runtime.pushHistory(state.index);
			if (playing) {
				runtime.setDesired(true);
			}
			playlist.skipTo(nativeSlot);
			return;
		}
		runtime.pushHistory(state.index);
		const nextState = selectIndex(state, target);
		runtime.setQueue(nextState);
		runtime.setPlayed(
			playedAfterAdvance(runtime.playedRef.current, target, state.items.length),
		);
		runtime.setDesired(playing);
		runtime.setPreserveFuture(true);
	}, [nativeSlotFor, options, playlist, runtime, wasPlaying]);

	const previous = useCallback(() => {
		const state = runtime.queueRef.current;
		if (runtime.statusRef.current.currentTime > 3) {
			void playlist.seekTo(0).catch(() => undefined);
			return;
		}
		const playing = wasPlaying();
		let target: number | null = null;
		while (runtime.historyRef.current.length > 0) {
			const candidate = runtime.popHistory();
			if (
				candidate !== undefined &&
				candidate >= 0 &&
				candidate < state.items.length &&
				candidate !== state.index
			) {
				target = candidate;
				break;
			}
		}
		if (target === null) {
			target = pickPreviousIndex(state, {
				shuffle: runtime.shuffleRef.current,
				repeat: runtime.repeatRef.current,
			});
		}
		if (target === null) {
			return;
		}
		options.markUserAction();
		const targetMedia = state.items[target];
		const nativeSlot =
			targetMedia === undefined ? null : nativeSlotFor(targetMedia, target);
		if (
			nativeSlot !== null &&
			playlist.trackCount === runtime.windowRef.current.length
		) {
			playlist.skipTo(nativeSlot);
			if (playing) {
				runtime.setDesired(true);
			}
			return;
		}
		const nextState = selectIndex(state, target);
		runtime.setQueue(nextState);
		runtime.setPlayed(new Set(runtime.playedRef.current).add(target));
		runtime.setDesired(playing);
	}, [nativeSlotFor, options, playlist, runtime, wasPlaying]);

	const toggle = useCallback(() => {
		const state = runtime.queueRef.current;
		if (state.items.length === 0) {
			return;
		}
		if (failed) {
			void retryPlayback();
			return;
		}
		const currentStatus = runtime.statusRef.current;
		const wantPause =
			currentStatus.playing ||
			(runtime.desiredPlayingRef.current &&
				(loading || currentStatus.isBuffering));
		if (wantPause) {
			runtime.setDesired(false);
			playlist.pause();
			return;
		}
		runtime.setDesired(true);
		if (loading) {
			return;
		}
		if (playlist.trackCount === 0) {
			void syncWindow({ playAfter: true });
			return;
		}
		if (isNearEnd(currentStatus)) {
			void (async () => {
				await playlist.seekTo(0).catch(() => undefined);
				playlist.play();
			})();
			return;
		}
		playlist.play();
	}, [failed, loading, playlist, retryPlayback, runtime, syncWindow]);

	const toggleShuffle = useCallback(() => {
		options.markUserAction();
		runtime.setShuffleValue(!runtime.shuffleRef.current);
	}, [options, runtime]);

	const cycleRepeat = useCallback(() => {
		options.markUserAction();
		const current = runtime.repeatRef.current;
		const nextRepeat: RepeatMode =
			current === "off" ? "all" : current === "all" ? "one" : "off";
		runtime.setRepeatValue(nextRepeat);
	}, [options, runtime]);

	const move = useCallback(
		(from: number, to: number) => {
			const state = runtime.queueRef.current;
			const length = state.items.length;
			if (from < 0 || from >= length || to < 0 || to >= length || from === to) {
				return;
			}
			options.markUserAction();
			runtime.clearHistory();
			const nextState = moveTrack(state, from, to);
			runtime.setQueue(nextState);
			runtime.setPlayed(movePlayedIndices(runtime.playedRef.current, from, to));
		},
		[options, runtime],
	);

	const clear = useCallback(() => {
		options.markUserAction();
		runtime.clearHistory();
		runtime.setQueue(emptyQueue);
		runtime.setPlayed(new Set());
		runtime.setDesired(false);
		runtime.clearWindow();
		runtime.clearSignedCache();
	}, [options, runtime]);

	const removeAt = useCallback(
		(index: number) => {
			const state = runtime.queueRef.current;
			if (index < 0 || index >= state.items.length) {
				return;
			}
			options.markUserAction();
			if (state.items.length === 1) {
				clear();
				return;
			}
			const nextState = removeTrack(state, index);
			runtime.clearHistory();
			runtime.setQueue(nextState);
			const nextPlayed = (() => {
				const result = new Set<number>();
				for (const value of runtime.playedRef.current) {
					if (value === index) {
						continue;
					}
					result.add(value > index ? value - 1 : value);
				}
				return result.size === 0 ? new Set([nextState.index]) : result;
			})();
			runtime.setPlayed(nextPlayed);
		},
		[clear, options, runtime],
	);

	return useMemo<AudioPlaylistControls>(
		() => ({
			playQueue,
			restoreQueue,
			enqueue,
			toggle,
			next,
			previous,
			select,
			toggleShuffle,
			cycleRepeat,
			move,
			removeAt,
			clear,
		}),
		[
			clear,
			cycleRepeat,
			enqueue,
			move,
			next,
			playQueue,
			previous,
			removeAt,
			restoreQueue,
			select,
			toggle,
			toggleShuffle,
		],
	);
}
