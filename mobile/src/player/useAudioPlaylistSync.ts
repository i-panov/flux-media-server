import { apiFetch } from "@flux/shared";
import { useEventListener } from "expo";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AppState, Platform } from "react-native";
import { advanceFromTrackChanged, decideFinish } from "./playlistEvents";
import {
	type AudioPlaylistPlayerOptions,
	loopModeFor,
	type PlaylistRuntime,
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

	const optionsRef = useRef(options);
	useEffect(() => {
		optionsRef.current = options;
	}, [options]);

	const setDesired = useCallback((value: boolean) => {
		desiredPlayingRef.current = value;
		setDesiredPlayingState(value);
	}, []);

	const runtime: PlaylistRuntime = useMemo<PlaylistRuntime>(
		() => ({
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
				optionsRef.current.setQueueState(next);
			},
			setPlayed(next) {
				playedRef.current = next;
				optionsRef.current.setPlayed(next);
			},
			setShuffleValue(next) {
				shuffleRef.current = next;
				optionsRef.current.setShuffle(next);
			},
			setRepeatValue(next) {
				repeatRef.current = next;
				optionsRef.current.setRepeat(next);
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
			clearSignedCache() {
				signedCacheRef.current.clear();
			},
		}),
		[playlist, setDesired],
	);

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
			let resolvedResult: Awaited<ReturnType<typeof resolveWindowEntries>>;
			try {
				resolvedResult = await resolveWindowEntries({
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
			if (resolvedResult.currentSlot < 0) {
				throw new Error("пустое окно воспроизведения");
			}
			const applied = applyAudioWindow({
				playlist,
				existing,
				target: resolvedResult.entries,
				currentSlot: resolvedResult.currentSlot,
				loopMode: loopModeFor(repeatRef.current, state.items.length),
				desiredPlaying: playAfter,
				isIOS: Platform.OS === "ios",
				currentTime: playlist.currentTime,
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
			retriedForRef.current = null;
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
		const decision = decideFinish({
			state,
			repeat: repeatRef.current,
			played: playedRef.current,
			shuffle: shuffleRef.current,
			desiredPlaying: desiredPlayingRef.current,
		});
		if (decision.kind === "restart") {
			if (decision.play) {
				void (async () => {
					await playlist.seekTo(0).catch(() => undefined);
					playlist.play();
				})();
			}
			return;
		}
		if (decision.kind === "advance") {
			pushHistory(historyRef, state.index);
			playedRef.current = decision.nextPlayed;
			options.setPlayed(decision.nextPlayed);
			syncSeqRef.current += 1;
			queueRef.current = decision.nextState;
			options.setQueueState(decision.nextState);
			setDesired(true);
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
			const state = queueRef.current;
			const advance = advanceFromTrackChanged({
				state,
				played: playedRef.current,
				existing: windowRef.current,
				previousIndex,
				currentIndex,
			});
			if (advance === null) {
				return;
			}
			if (currentIndex < previousIndex) {
				const stack = historyRef.current;
				if (stack[stack.length - 1] === advance.nextState.index) {
					stack.pop();
				}
			}
			playedRef.current = advance.nextPlayed;
			options.setPlayed(advance.nextPlayed);
			syncSeqRef.current += 1;
			queueRef.current = advance.nextState;
			options.setQueueState(advance.nextState);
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
		desiredPlaying,
		syncWindow,
		retryPlayback,
	};
}
