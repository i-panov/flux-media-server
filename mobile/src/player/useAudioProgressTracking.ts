import {
	buildProgressPayload,
	deleteProgress,
	RESET_POSITION_SECONDS,
	saveProgress,
	shouldDeleteProgress,
	shouldSaveProgress,
} from "@flux/shared";
import { useEventListener } from "expo";
import type { AudioPlaylist } from "expo-audio";
import { useCallback, useEffect, useRef } from "react";
import { useInvalidateContinueWatching } from "../api/progress";
import type { MutableRef } from "./playlistRuntime";
import type { AudioWindowEntry } from "./playlistSync";

interface UseAudioProgressTrackingOptions {
	/** Текущий трек; 0 — очередь пуста. */
	mediaId: number;
	playlist: AudioPlaylist;
	/** Окно: по currentIndex события определяем фактический mediaId. */
	windowRef: MutableRef<AudioWindowEntry[]>;
	/** Окно загружено и готово принимать события прогресса. */
	sourceReady: boolean;
	/** Идёт подготовка/пересборка окна: статусы не сохраняем. */
	sourceLoading: boolean;
}

export interface AudioProgressTracking {
	/** Сообщить хуку о ручном seek: возврат в 0 удаляет прогресс. */
	handleSeek: (seconds: number) => void;
}

// PUT/DELETE сериализуем: иначе поздний PUT после reset воскресил бы
// удалённую запись. После успеха чистим ряд «Продолжить».
function chainProgressWrite(
	chain: Promise<unknown>,
	write: () => Promise<unknown>,
	refresh: () => void,
	onError?: () => void,
): Promise<unknown> {
	return chain
		.then(write)
		.then(refresh)
		.catch(() => {
			onError?.();
		});
}

// Сохранение аудиопрогресса поверх нативного AudioPlaylist: те же пороги,
// что у видео. На trackChanged эффект mediaId сохраняет позицию предыдущего
// трека до сброса состояния.
export function useAudioProgressTracking({
	mediaId,
	playlist,
	windowRef,
	sourceReady,
	sourceLoading,
}: UseAudioProgressTrackingOptions): AudioProgressTracking {
	const refreshContinue = useInvalidateContinueWatching("audio");
	const trackedIdRef = useRef<number | null>(null);
	const sourceReadyRef = useRef(sourceReady);
	const sourceLoadingRef = useRef(sourceLoading);
	const lastPosition = useRef(0);
	const lastDuration = useRef(0);
	const lastSavedPosition = useRef(-1);
	const lastSavedAt = useRef<number | null>(null);
	const hasPlayed = useRef(false);
	const ended = useRef(false);
	const wasPlaying = useRef(false);
	const wasAwayFromStart = useRef(false);
	const resetSent = useRef(false);
	const writeChain = useRef<Promise<unknown>>(Promise.resolve());
	useEffect(() => {
		sourceReadyRef.current = sourceReady;
		sourceLoadingRef.current = sourceLoading;
	}, [sourceLoading, sourceReady]);
	const persistFor = useCallback(
		(trackId: number, position: number, duration: number, force: boolean) => {
			const payload = buildProgressPayload(trackId, position, duration);
			const now = Date.now();
			const save = shouldSaveProgress({
				position: payload.position,
				duration: payload.duration,
				now,
				lastSavedAt: lastSavedAt.current,
				lastSavedPosition: lastSavedPosition.current,
				force,
				ended: ended.current,
			});
			if (!save) {
				return;
			}
			lastSavedPosition.current = payload.position;
			lastSavedAt.current = now;
			resetSent.current = false;
			writeChain.current = chainProgressWrite(
				writeChain.current,
				() => saveProgress(payload),
				refreshContinue,
			);
		},
		[refreshContinue],
	);

	const removeProgressFor = useCallback(
		async (trackId: number) => {
			if (resetSent.current) {
				return;
			}
			resetSent.current = true;
			lastSavedPosition.current = 0;
			lastSavedAt.current = Date.now();
			const task = chainProgressWrite(
				writeChain.current,
				() => deleteProgress(trackId),
				refreshContinue,
				() => {
					resetSent.current = false;
				},
			);
			writeChain.current = task;
			await task;
		},
		[refreshContinue],
	);

	const notePosition = useCallback(
		(position: number) => {
			if (position > RESET_POSITION_SECONDS) {
				wasAwayFromStart.current = true;
				return;
			}
			const trackId = trackedIdRef.current;
			if (trackId === null) {
				return;
			}
			const remove = shouldDeleteProgress({
				position,
				playedOnce: hasPlayed.current,
				wasAwayFromStart: wasAwayFromStart.current,
				ended: ended.current,
				alreadyDeleted: resetSent.current,
			});
			if (remove) {
				void removeProgressFor(trackId);
			}
		},
		[removeProgressFor],
	);

	const handleSeek = useCallback(
		(seconds: number) => {
			const position = Number.isFinite(seconds) ? Math.max(seconds, 0) : 0;
			lastPosition.current = position;
			notePosition(position);
		},
		[notePosition],
	);

	const switchTrack = useCallback(
		(nextId: number) => {
			const previous = trackedIdRef.current;
			const normalized = nextId > 0 ? nextId : null;
			if (previous === normalized) {
				return;
			}
			if (previous !== null && hasPlayed.current && !ended.current) {
				persistFor(previous, lastPosition.current, lastDuration.current, true);
			}
			if (previous !== null) {
				lastPosition.current = 0;
				lastDuration.current = 0;
				lastSavedPosition.current = -1;
				lastSavedAt.current = null;
				hasPlayed.current = false;
				ended.current = false;
				wasPlaying.current = false;
				wasAwayFromStart.current = false;
				resetSent.current = false;
			}
			trackedIdRef.current = normalized;
		},
		[persistFor],
	);

	// Статус нового трека может прийти до эффекта по mediaId: id берём из окна.
	useEventListener(playlist, "trackChanged", ({ currentIndex }) => {
		const entry = windowRef.current[currentIndex];
		if (entry !== undefined) {
			switchTrack(entry.media.id);
		}
	});

	useEventListener(playlist, "playlistStatusUpdate", (event) => {
		const nativeEntry = windowRef.current[event.currentIndex];
		if (nativeEntry !== undefined) {
			if (nativeEntry.media.id !== trackedIdRef.current) {
				switchTrack(nativeEntry.media.id);
			}
		}
		if (sourceLoadingRef.current || !sourceReadyRef.current) {
			return;
		}
		const trackId = trackedIdRef.current;
		if (trackId === null) return;
		const current = Number.isFinite(event.currentTime)
			? Math.max(event.currentTime, 0)
			: 0;
		const duration =
			Number.isFinite(event.duration) && event.duration > 0
				? event.duration
				: lastDuration.current;
		lastPosition.current = current;
		if (duration > 0) {
			lastDuration.current = duration;
		}
		if (event.didJustFinish) {
			const total = duration > 0 ? duration : lastDuration.current;
			if (total <= 0) {
				return;
			}
			lastPosition.current = total;
			lastDuration.current = total;
			ended.current = true;
			wasAwayFromStart.current = false;
			persistFor(trackId, total, total, true);
			return;
		}
		if (event.playing) {
			hasPlayed.current = true;
			wasPlaying.current = true;
			ended.current = false;
		}
		notePosition(current);
		if (event.playing) {
			persistFor(trackId, current, duration, false);
			return;
		}
		if (wasPlaying.current && !ended.current) {
			wasPlaying.current = false;
			persistFor(trackId, current, duration, true);
		}
	});

	// Смена трека (в т.ч. нативный автопереход): сохраняем позицию
	// предыдущего и сбрасываем состояние, чтобы она не приклеилась к новому.
	useEffect(() => {
		switchTrack(mediaId);
	}, [mediaId, switchTrack]);

	useEffect(() => {
		return () => {
			const trackId = trackedIdRef.current;
			if (trackId === null || !hasPlayed.current || ended.current) {
				return;
			}
			persistFor(trackId, lastPosition.current, lastDuration.current, true);
		};
	}, [persistFor]);

	return { handleSeek };
}
