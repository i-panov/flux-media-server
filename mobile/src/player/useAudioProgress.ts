import type { AudioPlaylist } from "expo-audio";
import { useAudioProgressTracking } from "./useAudioProgressTracking";

interface UseAudioProgressOptions {
	/** Текущий трек; 0 — очередь пуста. */
	mediaId: number;
	playlist: AudioPlaylist;
	sourceReady: boolean;
	sourceLoading: boolean;
}

export interface AudioProgressState {
	/** Сообщить хуку о ручном seek: возврат в 0 удаляет прогресс. */
	handleSeek: (seconds: number) => void;
}

// Аудио всегда стартует с нуля (как и раньше): прогресс сохраняем только
// для восстановления mini-player, server-resume к аудио не применяется.
export function useAudioProgress({
	mediaId,
	playlist,
	sourceReady,
	sourceLoading,
}: UseAudioProgressOptions): AudioProgressState {
	return useAudioProgressTracking({
		mediaId,
		playlist,
		sourceReady,
		sourceLoading,
	});
}
