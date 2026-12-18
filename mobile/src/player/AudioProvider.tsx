import { currentMedia, type Media, type RepeatMode } from "@flux/shared";
import { useReleasingSharedObject } from "expo";
import {
	createAudioPlaylist,
	setAudioModeAsync,
	useAudioPlaylistStatus,
} from "expo-audio";
import {
	createContext,
	type ReactNode,
	useContext,
	useEffect,
	useMemo,
	useRef,
} from "react";
import { useContinueWatching } from "../api/progress";
import { useLocalReset } from "../auth/reset";
import { useDownloadedPathResolver } from "../downloads/DownloadProvider";
import { t, useLanguage } from "../i18n";
import { setPlayingMediaId } from "../media/playbackRegistry";
import { useAudioArtistSync } from "./useAudioArtistSync";
import {
	type AudioPlaylistControls,
	useAudioPlaylistPlayer,
} from "./useAudioPlaylistPlayer";
import { useAudioProgress } from "./useAudioProgress";
import { useAudioQueueState } from "./useAudioQueueState";
import { useAudioRate } from "./useAudioRate";
import { useAudioSeek } from "./useAudioSeek";

// 500 мс — дефолт expo-audio: мини-бару хватает, лишних перерисовок нет.
const STATUS_UPDATE_INTERVAL_MS = 500;

export interface AudioState {
	queue: Media[];
	index: number;
	current: Media | null;
	/** Играет или вот-вот заиграет: иконка не должна отставать на 500 мс. */
	displayPlaying: boolean;
	currentTime: number;
	duration: number;
	shuffle: boolean;
	repeat: RepeatMode;
	error: string | null;
	loading: boolean;
	buffering: boolean;
	rate: number;
}

export interface AudioActions extends AudioPlaylistControls {
	seek: (seconds: number) => void;
	cycleRate: () => void;
}

const AudioStateContext = createContext<AudioState | null>(null);
const AudioActionsContext = createContext<AudioActions | null>(null);

export function useAudioState(): AudioState {
	const value = useContext(AudioStateContext);
	if (value === null) {
		throw new Error("useAudioState must be used inside AudioProvider");
	}
	return value;
}

export function useAudioActions(): AudioActions {
	const value = useContext(AudioActionsContext);
	if (value === null) {
		throw new Error("useAudioActions must be used inside AudioProvider");
	}
	return value;
}

// Actions-контекст должен иметь неизменную идентичность: методы читают
// свежие замыкания из ref, а подписчики не ререндерятся от currentTime.
function useStableAudioActions(actions: AudioActions): AudioActions {
	const latest = useRef(actions);
	useEffect(() => {
		latest.current = actions;
	}, [actions]);
	return useMemo<AudioActions>(
		() => ({
			playQueue: (items, startIndex) =>
				latest.current.playQueue(items, startIndex),
			restoreQueue: (items, startIndex) =>
				latest.current.restoreQueue(items, startIndex),
			enqueue: (media) => latest.current.enqueue(media),
			toggle: () => latest.current.toggle(),
			next: () => latest.current.next(),
			previous: () => latest.current.previous(),
			select: (index) => latest.current.select(index),
			toggleShuffle: () => latest.current.toggleShuffle(),
			cycleRepeat: () => latest.current.cycleRepeat(),
			move: (from, to) => latest.current.move(from, to),
			removeAt: (index) => latest.current.removeAt(index),
			clear: () => latest.current.clear(),
			seek: (seconds) => latest.current.seek(seconds),
			cycleRate: () => latest.current.cycleRate(),
		}),
		[],
	);
}

export function AudioProvider({ children }: { children: ReactNode }) {
	useLanguage();
	// Нативный AudioPlaylist (ExoPlayer/AVQueuePlayer): JS держит каноническую
	// очередь и подписанные источники, а окно [prev?, current, next1, next2]
	// играет и переключает треки без JS-цикла.
	const playlist = useReleasingSharedObject(
		() =>
			createAudioPlaylist({
				sources: [],
				updateInterval: STATUS_UPDATE_INTERVAL_MS,
				loop: "none",
			}),
		[],
	);
	const status = useAudioPlaylistStatus(playlist);
	const {
		queueState,
		setQueueState,
		played,
		setPlayed,
		shuffle,
		repeat,
		setShuffle,
		setRepeat,
		markUserAction,
		hydrated: queueHydrated,
	} = useAudioQueueState();
	const current = currentMedia(queueState);
	useEffect(() => {
		setPlayingMediaId(current?.id ?? null);
		return () => setPlayingMediaId(null);
	}, [current?.id]);
	const getDownloadedPath = useDownloadedPathResolver();

	const player = useAudioPlaylistPlayer({
		playlist,
		status,
		queueState,
		setQueueState,
		played,
		setPlayed,
		shuffle,
		repeat,
		setShuffle,
		setRepeat,
		markUserAction,
		getDownloadedPath,
		hydrated: queueHydrated,
	});
	const progress = useAudioProgress({
		mediaId: current?.id ?? 0,
		playlist,
		windowRef: player.windowRef,
		sourceReady: status.isLoaded && status.trackCount > 0,
		sourceLoading: player.loading,
	});
	const { rate, cycleRate } = useAudioRate(playlist);
	const seek = useAudioSeek(playlist, progress.handleSeek);
	useAudioArtistSync(queueState, setQueueState, current, playlist);

	// Незаконченный аудиотрек при пустой очереди: mini-player на паузе.
	const continueAudio = useContinueWatching("audio");
	const audioRestoredRef = useRef(false);
	useEffect(() => {
		if (!queueHydrated || audioRestoredRef.current) {
			return;
		}
		if (queueState.items.length > 0) {
			audioRestoredRef.current = true;
			return;
		}
		const entry = continueAudio.data?.[0];
		if (entry === undefined) {
			return;
		}
		audioRestoredRef.current = true;
		player.controls.restoreQueue([entry.media], 0);
	}, [
		continueAudio.data,
		player.controls,
		queueHydrated,
		queueState.items.length,
	]);

	// Один аудиосеанс на приложение: фон и lock screen требуют doNotMix.
	useEffect(() => {
		setAudioModeAsync({
			playsInSilentMode: true,
			shouldPlayInBackground: true,
			interruptionMode: "doNotMix",
		}).catch((error: unknown) => {
			console.warn("flux-audio: не удалось настроить аудиорежим", error);
		});
	}, []);

	// Выход из аккаунта и смена сервера не оставляют очередь прошлого
	// пользователя/origin. Событие эмитится только на переходе user → null,
	// поэтому холодный старт без входа сохранённую очередь не стирает.
	useLocalReset(() => {
		audioRestoredRef.current = false;
		player.controls.clear();
		setShuffle(false);
		setRepeat("off");
	});

	const loading =
		player.loading || (current !== null && !status.isLoaded && !player.failed);
	const duration =
		status.duration > 0 ? status.duration : (current?.duration ?? 0);
	const actions: AudioActions = {
		...player.controls,
		seek,
		cycleRate,
	};
	const stableActions = useStableAudioActions(actions);

	const state: AudioState = {
		queue: queueState.items,
		index: queueState.index,
		current,
		displayPlaying:
			status.playing ||
			(player.desiredPlaying && (loading || status.isBuffering)),
		currentTime: status.currentTime,
		duration,
		shuffle,
		repeat,
		error: player.failed ? t("audio.player.error") : null,
		loading,
		buffering: status.isBuffering,
		rate,
	};

	return (
		<AudioActionsContext.Provider value={stableActions}>
			<AudioStateContext.Provider value={state}>
				{children}
			</AudioStateContext.Provider>
		</AudioActionsContext.Provider>
	);
}
