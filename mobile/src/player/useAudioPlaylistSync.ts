import { apiFetch, pickNextIndex, selectIndex } from "@flux/shared";
import { useEventListener } from "expo";
import { useCallback, useEffect, useRef, useState } from "react";
import { AppState } from "react-native";
import {
	type AudioPlaylistPlayerOptions,
	loopModeFor,
	type PlaylistRuntime,
	playedAfterAdvance,
	pushHistory,
} from "./playlistRuntime";
import {
	type AudioWindowEntry,
	applyAudioWindow,
	resolveWindowEntries,
	type SignedSource,
} from "./playlistSync";
import { extendPlaylistWindow, planPlaylistWindow } from "./playlistWindow";

export interface SyncResult {
	readonly runtime: PlaylistRuntime;
	readonly loading: boolean;
	readonly failed: boolean;
	readonly generation: number;
	readonly desiredPlaying: boolean;
	readonly syncWindow: (options?: {
		preserveFuture?: boolean;
		forceReload?: boolean;
		seekPosition?: number;
		playAfter?: boolean;
	}) => Promise<void>;
	readonly retryPlayback: () => Promise<void>;
}

// eslint-disable-next-line max-lines-per-function -- синхронизация окна, события плейлиста и recovery в одном владельце рантайма.
export function useAudioPlaylistSync(
	options: AudioPlaylistPlayerOptions,
): SyncResult {
	const { playlist, status } = options;
	const [loading, setLoading] = useState(false);
	const [failed, setFailed] = useState(false);
	const [generation, setGeneration] = useState(0);
	const [desiredPlaying, setDesiredPlayingState] = useState(false);

	const queueRef = useRef(options.queueState);
	const playedRef = useRef(options.played);
	const shuffleRef = useRef(options.shuffle);
	const repeatRef = useRef(options.repeat);
	const statusRef = useRef(status);
	const desiredPlayingRef = useRef(false);
	const historyRef = useRef<number[]>([]);
	const windowRef = useRef<AudioWindowEntry[]>([]);
	const signedCacheRef = useRef(new Map<number, SignedSource>());
	const syncSeqRef = useRef(0);
	const preserveFutureRef = useRef(false);
	const pendingSeekRef = useRef<{
		mediaId: number;
		position: number;
		play: boolean;
	} | null>(null);
	const recoveringRef = useRef(false);
	const retriedForRef = useRef<number | null>(null);
	const lastMediaIdRef = useRef<number | null>(null);

	const setDesired = useCallback((value: boolean) => {
		desiredPlayingRef.current = value;
		setDesiredPlayingState(value);
	}, []);

	const runtime: PlaylistRuntime = {
		playlist,
		queueRef,
		playedRef,
		shuffleRef,
		repeatRef,
		statusRef,
		desiredPlayingRef,
		historyRef,
		windowRef,
		signedCacheRef,
		syncSeqRef,
		preserveFutureRef,
		pendingSeekRef,
		retriedForRef,
		setDesired,
		setLoading,
		setFailed,
		setQueue(next) {
			syncSeqRef.current += 1;
			queueRef.current = next;
			options.setQueueState(next);
		},
		setPlayed(next) {
			playedRef.current = next;
			options.setPlayed(next);
		},
		setShuffleValue(next) {
			shuffleRef.current = next;
			options.setShuffle(next);
		},
		setRepeatValue(next) {
			repeatRef.current = next;
			options.setRepeat(next);
		},
		setPreserveFuture(value) {
			preserveFutureRef.current = value;
		},
		clearHistory() {
			historyRef.current = [];
		},
		pushHistory(index) {
			pushHistory(historyRef, index);
		},
		popHistory() {
			return historyRef.current.pop();
		},
		clearWindow() {
			windowRef.current = [];
			pendingSeekRef.current = null;
			playlist.pause();
			playlist.clear();
			playlist.clearLockScreenControls();
			setFailed(false);
			setLoading(false);
		},
	};

	const syncWindow = useCallback(
		async (syncOptions?: {
			preserveFuture?: boolean;
			forceReload?: boolean;
			seekPosition?: number;
			playAfter?: boolean;
		}) => {
			const seq = ++syncSeqRef.current;
			const state = queueRef.current;
			if (state.items.length === 0) {
				windowRef.current = [];
				pendingSeekRef.current = null;
				playlist.pause();
				playlist.clear();
				playlist.clearLockScreenControls();
				setLoading(false);
				setFailed(false);
				if (lastMediaIdRef.current !== null) {
					lastMediaIdRef.current = null;
					setGeneration((value) => value + 1);
				}
				return;
			}
			const planOptions = {
				shuffle: shuffleRef.current,
				repeat: repeatRef.current,
				played: playedRef.current,
				previousIndex: historyRef.current.at(-1) ?? null,
			};
			const existing = windowRef.current;
			const plan = syncOptions?.preserveFuture
				? extendPlaylistWindow(
						existing.map((entry) => entry.queueIndex),
						state,
						planOptions,
					)
				: planPlaylistWindow(state, planOptions);
			if (plan.indices.length === 0) {
				return;
			}
			const targetMediaId =
				state.items[plan.indices[plan.currentSlot] ?? state.index]?.id ?? null;
			const currentAlready = existing.some(
				(entry) => entry.media.id === targetMediaId,
			);
			if (!currentAlready) {
				setLoading(true);
			}
			let entries: AudioWindowEntry[];
			try {
				entries = await resolveWindowEntries({
					state,
					planIndices: plan.indices,
					currentSlot: plan.currentSlot,
					existing,
					signedCache: signedCacheRef.current,
					getDownloadedPath: options.getDownloadedPath,
				});
			} catch (error) {
				if (seq !== syncSeqRef.current) {
					return;
				}
				console.warn("flux-audio: не удалось подготовить окно", error);
				setLoading(false);
				if (!currentAlready) {
					setFailed(true);
				}
				return;
			}
			if (seq !== syncSeqRef.current) {
				return;
			}
			const playAfter = syncOptions?.playAfter ?? desiredPlayingRef.current;
			if (syncOptions?.playAfter !== undefined) {
				desiredPlayingRef.current = playAfter;
				setDesiredPlayingState(playAfter);
			}
			const applied = applyAudioWindow({
				playlist,
				existing,
				target: entries,
				currentSlot: plan.currentSlot,
				loopMode: loopModeFor(repeatRef.current, state.items.length),
				desiredPlaying: playAfter,
				...(syncOptions?.forceReload === true ? { forceReload: true } : {}),
				...(syncOptions?.seekPosition === undefined
					? {}
					: { seekPosition: syncOptions.seekPosition }),
			});
			windowRef.current = applied.entries;
			pendingSeekRef.current = applied.pendingSeek;
			if (applied.pendingSeek === null && syncOptions?.playAfter === false) {
				playlist.pause();
			}
			const mediaId = applied.entries[plan.currentSlot]?.media.id ?? null;
			if (lastMediaIdRef.current !== mediaId) {
				lastMediaIdRef.current = mediaId;
				retriedForRef.current = null;
				setGeneration((value) => value + 1);
			}
			setFailed(false);
			setLoading(false);
		},
		[options.getDownloadedPath, playlist],
	);

	const syncWindowRef = useRef(syncWindow);
	useEffect(() => {
		syncWindowRef.current = syncWindow;
	}, [syncWindow]);

	const recoverPlayback = useCallback(async () => {
		const state = queueRef.current;
		const media = state.items[state.index];
		if (media === undefined || recoveringRef.current) {
			return;
		}
		if (retriedForRef.current === media.id) {
			setFailed(true);
			setLoading(false);
			return;
		}
		recoveringRef.current = true;
		retriedForRef.current = media.id;
		const position = Number.isFinite(playlist.currentTime)
			? playlist.currentTime
			: 0;
		const play = desiredPlayingRef.current || playlist.playing;
		setLoading(true);
		try {
			await apiFetch<unknown>("/auth/me");
			signedCacheRef.current.delete(media.id);
			await syncWindowRef.current({
				forceReload: true,
				seekPosition: position,
				playAfter: play,
			});
		} catch {
			setFailed(true);
			setLoading(false);
		} finally {
			recoveringRef.current = false;
		}
	}, [playlist]);

	const retryPlayback = useCallback(async () => {
		const state = queueRef.current;
		const media = state.items[state.index];
		if (media === undefined) {
			return;
		}
		retriedForRef.current = null;
		signedCacheRef.current.delete(media.id);
		setFailed(false);
		await recoverPlayback();
	}, [recoverPlayback]);

	const handleFinish = useCallback(() => {
		const state = queueRef.current;
		if (state.items.length === 0) {
			return;
		}
		const repeat = repeatRef.current;
		if (repeat === "one") {
			if (desiredPlayingRef.current) {
				void (async () => {
					await playlist.seekTo(0).catch(() => undefined);
					playlist.play();
				})();
			}
			return;
		}
		if (repeat === "all") {
			const target = pickNextIndex(state, {
				shuffle: shuffleRef.current,
				repeat,
				played: playedRef.current,
			});
			if (target !== null && target !== state.index) {
				pushHistory(historyRef, state.index);
				const nextPlayed = playedAfterAdvance(
					playedRef.current,
					target,
					state.items.length,
				);
				playedRef.current = nextPlayed;
				options.setPlayed(nextPlayed);
				syncSeqRef.current += 1;
				const nextState = selectIndex(state, target);
				queueRef.current = nextState;
				options.setQueueState(nextState);
				setDesired(true);
				return;
			}
			void (async () => {
				await playlist.seekTo(0).catch(() => undefined);
				playlist.play();
			})();
			return;
		}
		setDesired(false);
		playlist.pause();
	}, [options, playlist, setDesired]);

	useEventListener(playlist, "playlistStatusUpdate", (event) => {
		const pending = pendingSeekRef.current;
		if (pending !== null && event.isLoaded) {
			const entry = windowRef.current[event.currentIndex];
			if (entry?.media.id === pending.mediaId) {
				pendingSeekRef.current = null;
				void (async () => {
					await playlist.seekTo(pending.position).catch(() => undefined);
					if (pending.play || desiredPlayingRef.current) {
						playlist.play();
					}
				})();
			}
		}
		const raw = event as unknown as {
			error?: unknown;
			didJustFinish?: boolean;
		};
		if (raw.error !== undefined && raw.error !== null) {
			void recoverPlayback();
			return;
		}
		if (raw.didJustFinish === true) {
			handleFinish();
		}
	});

	useEventListener(
		playlist,
		"trackChanged",
		({ previousIndex, currentIndex }) => {
			const existing = windowRef.current;
			const oldEntry = existing[previousIndex];
			const newEntry = existing[currentIndex];
			if (oldEntry === undefined || newEntry === undefined) {
				return;
			}
			const state = queueRef.current;
			let nextIndex = newEntry.queueIndex;
			if (state.items[nextIndex]?.id !== newEntry.media.id) {
				const found = state.items.findIndex(
					(item) => item.id === newEntry.media.id,
				);
				if (found < 0) {
					return;
				}
				nextIndex = found;
			}
			if (nextIndex === state.index) {
				return;
			}
			if (currentIndex < previousIndex) {
				const stack = historyRef.current;
				if (stack[stack.length - 1] === nextIndex) {
					stack.pop();
				}
			} else {
				pushHistory(historyRef, state.index);
			}
			const nextPlayed = playedAfterAdvance(
				playedRef.current,
				nextIndex,
				state.items.length,
			);
			playedRef.current = nextPlayed;
			options.setPlayed(nextPlayed);
			syncSeqRef.current += 1;
			const nextState = selectIndex(state, nextIndex);
			queueRef.current = nextState;
			options.setQueueState(nextState);
			preserveFutureRef.current = true;
		},
	);

	useEffect(() => {
		queueRef.current = options.queueState;
		playedRef.current = options.played;
		shuffleRef.current = options.shuffle;
		repeatRef.current = options.repeat;
		statusRef.current = status;
	}, [
		options.played,
		options.queueState,
		options.repeat,
		options.shuffle,
		status,
	]);

	useEffect(() => {
		queueRef.current = options.queueState;
		playedRef.current = options.played;
		shuffleRef.current = options.shuffle;
		repeatRef.current = options.repeat;
		if (!options.hydrated) {
			return;
		}
		const preserve = preserveFutureRef.current;
		preserveFutureRef.current = false;
		void syncWindow({ preserveFuture: preserve });
	}, [
		options.hydrated,
		options.played,
		options.queueState,
		options.repeat,
		options.shuffle,
		syncWindow,
	]);

	useEffect(
		() => () => {
			playlist.pause();
			playlist.clear();
			playlist.clearLockScreenControls();
		},
		[playlist],
	);

	useEffect(() => {
		const subscription = AppState.addEventListener("change", (next) => {
			if (next === "active") {
				void syncWindowRef.current({ preserveFuture: true });
			}
		});
		return () => subscription.remove();
	}, []);

	return {
		runtime,
		loading,
		failed,
		generation,
		desiredPlaying,
		syncWindow,
		retryPlayback,
	};
}
