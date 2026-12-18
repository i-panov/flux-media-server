import type {
	AudioPlaylistControls,
	AudioPlaylistPlayerOptions,
	MutableRef,
} from "./playlistRuntime";
import type { AudioWindowEntry } from "./playlistSync";
import { useAudioPlaylistControls } from "./useAudioPlaylistControls";
import { useAudioPlaylistSync } from "./useAudioPlaylistSync";

export type { AudioPlaylistControls };

export interface AudioPlaylistPlayerResult {
	readonly loading: boolean;
	readonly failed: boolean;
	readonly desiredPlaying: boolean;
	readonly windowRef: MutableRef<AudioWindowEntry[]>;
	readonly controls: AudioPlaylistControls;
}

// Композиция нативного плейлиста: sync покупает окно и события, controls
// переводят действия UI/queue state в команды плейлиста.
export function useAudioPlaylistPlayer(
	options: AudioPlaylistPlayerOptions,
): AudioPlaylistPlayerResult {
	const sync = useAudioPlaylistSync(options);
	const controls = useAudioPlaylistControls({
		runtime: sync.runtime,
		options,
		failed: sync.failed,
		loading: sync.loading,
		syncWindow: sync.syncWindow,
		retryPlayback: sync.retryPlayback,
	});
	return {
		loading: sync.loading,
		failed: sync.failed,
		desiredPlaying: sync.desiredPlaying,
		windowRef: sync.runtime.windowRef,
		controls,
	};
}
