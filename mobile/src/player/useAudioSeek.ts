import type { AudioPlaylist } from "expo-audio";
import { useCallback } from "react";

// Seek из полного плеера: отмечает действие пользователя и синхронизирует
// прогресс.
export function useAudioSeek(
	playlist: AudioPlaylist,
	handleSeek: (seconds: number) => void,
): (seconds: number) => void {
	return useCallback(
		(seconds: number) => {
			if (!Number.isFinite(seconds)) {
				return;
			}
			const position = Math.max(0, seconds);
			handleSeek(position);
			void playlist.seekTo(position).catch(() => {
				// Источник ещё не загружен: seek применится при следующем play.
			});
		},
		[handleSeek, playlist],
	);
}
