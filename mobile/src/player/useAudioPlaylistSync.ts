import { apiFetch } from "@flux/shared";
import { useEventListener } from "expo";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AppState, Platform } from "react-native";
import {
	advanceFromTrackChanged,
	decideFinish,
	shouldSyncExternalPause,
	updateHistoryForTrackChange,
} from "./playlistEvents";
import {
	type AudioPlaylistPlayerOptions,
	createPlaylistRuntime,
	loopModeFor,
	type PlaylistRuntime,
	pushHistory,
} from "./playlistRuntime";
import {
	type AudioWindowEntry,
	applyAudioWindow,
	nextWindowRenewalMs,
	pendingSeekAfterSync,
	resolveWindowEntries,
	type SignedSource,
	shouldPauseAfterApply,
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

// Операция syncWindow после паузы из шортката/lock screen не должна
// возобновлять воспроизведение; защитное окно гасит эхо pause/play.
const PLAY_INTENT_GRACE_MS = 1500;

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
	const syncingCountRef = useRef(0);
	const playIntentAtRef = useRef(0);
	const preserveFutureRef = useRef(false);
	const pendingSeekRef = useRef<{
		mediaId: number;
		position: number;
		play: boolean;
	} | null>(null);
	const recoveringRef = useRef(false);
	const retriedForRef = useRef<number | null>(null);
	const renewTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
	const syncWindowRef = useRef<
		(options?: {
			preserveFuture?: boolean;
			forceReload?: boolean;
			seekPosition?: number;
			playAfter?: boolean;
		}) => Promise<void>
	>(async () => undefined);

	const clearRenewTimer = useCallback(() => {
		if (renewTimerRef.current !== null) {
			clearTimeout(renewTimerRef.current);
			renewTimerRef.current = null;
		}
	}, []);

	const optionsRef = useRef(options);
	useEffect(() => {
		optionsRef.current = options;
	}, [options]);

	const setDesired = useCallback((value: boolean) => {
		desiredPlayingRef.current = value;
		if (value) {
			playIntentAtRef.current = Date.now();
		}
		setDesiredPlayingState(value);
	}, []);

	const runtime: PlaylistRuntime = useMemo<PlaylistRuntime>(
		() =>
			// eslint-disable-next-line react-hooks/refs -- фабрика runtime только сохраняет refs; читают их обработчики событий.
			createPlaylistRuntime({
				playlist,
				optionsRef,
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
				clearRenewTimer,
			}),
		[clearRenewTimer, playlist, setDesired],
	);

	// Переподписывает хвост окна до истечения TTL, пока играет длинный
	// текущий трек; текущий URL не трогаем, чтобы не пересобирать плейлист.
	const scheduleRenewal = useCallback(() => {
		clearRenewTimer();
		const state = queueRef.current;
		const currentId = state.items[state.index]?.id ?? null;
		const delay = nextWindowRenewalMs(windowRef.current, currentId);
		if (delay === null) {
			return;
		}
		renewTimerRef.current = setTimeout(() => {
			renewTimerRef.current = null;
			void syncWindowRef.current({ preserveFuture: true });
		}, delay);
	}, [clearRenewTimer]);

	const syncWindow = useCallback(
		async (syncOptions?: {
			preserveFuture?: boolean;
			forceReload?: boolean;
			seekPosition?: number;
			playAfter?: boolean;
		}) => {
			const seq = ++syncSeqRef.current;
			syncingCountRef.current += 1;
			try {
				const state = queueRef.current;
				if (state.items.length === 0) {
					clearRenewTimer();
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
					state.items[plan.indices[plan.currentSlot] ?? state.index]?.id ??
					null;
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
						...(syncOptions?.forceReload === true ? { forceSign: true } : {}),
					});
				} catch (error) {
					if (seq !== syncSeqRef.current) {
						return;
					}
					console.warn("flux-audio: не удалось подготовить окно", error);
					// Старый нативный плейлист не должен продолжать играть,
					// пока JS-очередь уже указывает на другой трек.
					playlist.pause();
					setLoading(false);
					setFailed(true);
					return;
				}
				if (seq !== syncSeqRef.current) {
					return;
				}
				const playAfter = syncOptions?.playAfter ?? desiredPlayingRef.current;
				if (syncOptions?.playAfter !== undefined) {
					desiredPlayingRef.current = playAfter;
					if (playAfter) {
						playIntentAtRef.current = Date.now();
					}
					setDesiredPlayingState(playAfter);
				}
				if (resolvedResult.currentSlot < 0) {
					throw new Error("пустое окно воспроизведения");
				}
				const pendingBefore = pendingSeekRef.current;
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
				pendingSeekRef.current = pendingSeekAfterSync({
					previous: pendingBefore,
					applied: applied.pendingSeek,
					rebuilt: applied.rebuilt,
					targetMediaId,
				});
				if (
					shouldPauseAfterApply(applied.pendingSeek, syncOptions?.playAfter)
				) {
					playlist.pause();
				}
				if (playAfter) {
					playIntentAtRef.current = Date.now();
				}
				if (
					retriedForRef.current !== null &&
					retriedForRef.current !== targetMediaId
				) {
					// Смена трека открывает новую попытку recovery для него.
					retriedForRef.current = null;
				}
				setFailed(false);
				setLoading(false);
				scheduleRenewal();
			} finally {
				syncingCountRef.current = Math.max(0, syncingCountRef.current - 1);
			}
		},
		[clearRenewTimer, options.getDownloadedPath, playlist, scheduleRenewal],
	);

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
		const mediaId = media.id;
		const seqAtStart = syncSeqRef.current;
		recoveringRef.current = true;
		retriedForRef.current = mediaId;
		const position = Number.isFinite(playlist.currentTime)
			? playlist.currentTime
			: 0;
		const play = desiredPlayingRef.current || playlist.playing;
		setLoading(true);
		try {
			await apiFetch<unknown>("/auth/me");
			if (
				seqAtStart !== syncSeqRef.current ||
				queueRef.current.items[queueRef.current.index]?.id !== mediaId
			) {
				return;
			}
			signedCacheRef.current.delete(mediaId);
			await syncWindowRef.current({
				forceReload: true,
				seekPosition: position,
				playAfter: play,
			});
		} catch {
			if (
				seqAtStart === syncSeqRef.current &&
				queueRef.current.items[queueRef.current.index]?.id === mediaId
			) {
				setFailed(true);
				setLoading(false);
			}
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
			playing?: boolean;
			isBuffering?: boolean;
			isLoaded?: boolean;
		};
		if (raw.error !== undefined && raw.error !== null) {
			void recoverPlayback();
			return;
		}
		if (
			shouldSyncExternalPause({
				playing: raw.playing,
				isBuffering: raw.isBuffering,
				isLoaded: raw.isLoaded,
				desiredPlaying: desiredPlayingRef.current,
				syncing: syncingCountRef.current,
				pendingSeek: pendingSeekRef.current !== null,
				sincePlayIntentMs: Date.now() - playIntentAtRef.current,
				graceMs: PLAY_INTENT_GRACE_MS,
			})
		) {
			setDesired(false);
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
			updateHistoryForTrackChange({
				history: historyRef.current,
				stateIndex: state.index,
				nextIndex: advance.nextState.index,
				previousIndex,
				currentIndex,
				historyWasPushed: advance.historyWasPushed,
			});
			const nextMediaId =
				advance.nextState.items[advance.nextState.index]?.id ?? null;
			if (
				retriedForRef.current !== null &&
				retriedForRef.current !== nextMediaId
			) {
				retriedForRef.current = null;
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
			clearRenewTimer();
			playlist.pause();
			playlist.clear();
			playlist.clearLockScreenControls();
		},
		[clearRenewTimer, playlist],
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
