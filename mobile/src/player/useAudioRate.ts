import type { AudioPlaylist } from "expo-audio";
import { useCallback, useState } from "react";
import { setPlaylistPlaybackRate } from "./playlistRuntime";
import { nextPlaybackRate } from "./videoControls";

export interface AudioRateState {
	rate: number;
	cycleRate: () => void;
}

// Скорость 0.5…2× тем же циклом, что у видео. Держим локально, чтобы
// быстрые тапы не зависели от задержки status.playbackRate.
export function useAudioRate(playlist: AudioPlaylist): AudioRateState {
	const [rate, setRate] = useState(1);
	const cycleRate = useCallback(() => {
		const next = nextPlaybackRate(rate);
		setRate(next);
		try {
			setPlaylistPlaybackRate(playlist, next);
		} catch {
			// Нет источника — скорость применится при следующем play.
		}
	}, [playlist, rate]);
	return { rate, cycleRate };
}
