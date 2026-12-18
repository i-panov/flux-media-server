import type { AudioQueueState, Media, RepeatMode } from "@flux/shared";
import type {
	AudioPlaylist,
	AudioPlaylistLoopMode,
	AudioPlaylistStatus,
} from "expo-audio";
import type { Dispatch, SetStateAction } from "react";
import type { AudioWindowEntry, SignedSource } from "./playlistSync";

export interface MutableRef<T> {
	current: T;
}

export interface PendingSeek {
	readonly mediaId: number;
	readonly position: number;
	readonly play: boolean;
}

export interface AudioPlaylistPlayerOptions {
	readonly playlist: AudioPlaylist;
	readonly status: AudioPlaylistStatus;
	readonly queueState: AudioQueueState;
	readonly setQueueState: Dispatch<SetStateAction<AudioQueueState>>;
	readonly played: ReadonlySet<number>;
	readonly setPlayed: Dispatch<SetStateAction<ReadonlySet<number>>>;
	readonly shuffle: boolean;
	readonly repeat: RepeatMode;
	readonly setShuffle: Dispatch<SetStateAction<boolean>>;
	readonly setRepeat: Dispatch<SetStateAction<RepeatMode>>;
	readonly markUserAction: () => void;
	readonly getDownloadedPath: (mediaId: number) => string | null;
	readonly hydrated: boolean;
}

export interface PlaylistRuntime {
	readonly playlist: AudioPlaylist;
	readonly queueRef: MutableRef<AudioQueueState>;
	readonly playedRef: MutableRef<ReadonlySet<number>>;
	readonly shuffleRef: MutableRef<boolean>;
	readonly repeatRef: MutableRef<RepeatMode>;
	readonly statusRef: MutableRef<AudioPlaylistStatus>;
	readonly desiredPlayingRef: MutableRef<boolean>;
	readonly historyRef: MutableRef<number[]>;
	readonly windowRef: MutableRef<AudioWindowEntry[]>;
	readonly signedCacheRef: MutableRef<Map<number, SignedSource>>;
	readonly syncSeqRef: MutableRef<number>;
	readonly preserveFutureRef: MutableRef<boolean>;
	readonly pendingSeekRef: MutableRef<PendingSeek | null>;
	readonly retriedForRef: MutableRef<number | null>;
	readonly setDesired: (value: boolean) => void;
	readonly setLoading: (value: boolean) => void;
	readonly setFailed: (value: boolean) => void;
	setQueue: (next: AudioQueueState) => void;
	setPlayed: (next: ReadonlySet<number>) => void;
	setShuffleValue: (next: boolean) => void;
	setRepeatValue: (next: RepeatMode) => void;
	setPreserveFuture: (value: boolean) => void;
	clearHistory: () => void;
	pushHistory: (index: number) => void;
	popHistory: () => number | undefined;
	clearWindow: () => void;
	clearSignedCache: () => void;
}

export interface AudioPlaylistControls {
	playQueue: (items: Media[], startIndex?: number) => void;
	restoreQueue: (items: Media[], startIndex?: number) => void;
	enqueue: (media: Media) => void;
	toggle: () => void;
	next: () => void;
	previous: () => void;
	select: (index: number) => void;
	toggleShuffle: () => void;
	cycleRepeat: () => void;
	move: (from: number, to: number) => void;
	removeAt: (index: number) => void;
	clear: () => void;
}

export function playedAfterAdvance(
	played: ReadonlySet<number>,
	target: number,
	length: number,
): Set<number> {
	return played.size >= length
		? new Set([target])
		: new Set(played).add(target);
}

export function isNearEnd(status: AudioPlaylistStatus): boolean {
	return (
		status.didJustFinish ||
		(status.duration > 0 && status.currentTime >= status.duration - 0.5)
	);
}

export function loopModeFor(
	repeat: RepeatMode,
	queueLength: number,
): AudioPlaylistLoopMode {
	if (repeat === "one") {
		return "single";
	}
	if (repeat === "all" && queueLength <= 1) {
		return "single";
	}
	return "none";
}

export function setPlaylistPlaybackRate(
	playlist: AudioPlaylist,
	rate: number,
): void {
	playlist.playbackRate = rate;
}

export function pushHistory(
	historyRef: MutableRef<number[]>,
	index: number,
): void {
	const MAX_HISTORY = 50;
	historyRef.current = [...historyRef.current.slice(-(MAX_HISTORY - 1)), index];
}

export interface PlaylistRuntimeFactoryArgs {
	readonly playlist: AudioPlaylist;
	readonly optionsRef: MutableRef<AudioPlaylistPlayerOptions>;
	readonly queueRef: MutableRef<AudioQueueState>;
	readonly playedRef: MutableRef<ReadonlySet<number>>;
	readonly shuffleRef: MutableRef<boolean>;
	readonly repeatRef: MutableRef<RepeatMode>;
	readonly statusRef: MutableRef<AudioPlaylistStatus>;
	readonly desiredPlayingRef: MutableRef<boolean>;
	readonly historyRef: MutableRef<number[]>;
	readonly windowRef: MutableRef<AudioWindowEntry[]>;
	readonly signedCacheRef: MutableRef<Map<number, SignedSource>>;
	readonly syncSeqRef: MutableRef<number>;
	readonly preserveFutureRef: MutableRef<boolean>;
	readonly pendingSeekRef: MutableRef<PendingSeek | null>;
	readonly retriedForRef: MutableRef<number | null>;
	readonly setDesired: (value: boolean) => void;
	readonly setLoading: (value: boolean) => void;
	readonly setFailed: (value: boolean) => void;
	readonly clearRenewTimer: () => void;
}

export function createPlaylistRuntime(
	args: PlaylistRuntimeFactoryArgs,
): PlaylistRuntime {
	const {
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
	} = args;
	return {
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
			clearRenewTimer();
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
	};
}
