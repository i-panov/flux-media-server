import type { AudioQueueState, Media } from "@flux/shared";
import type { AudioPlaylist } from "expo-audio";
import { type Dispatch, type SetStateAction, useEffect, useRef } from "react";
import { useMediaArtists } from "../api/metadata";
import { lockScreenArtwork } from "./lockScreenArtwork";
import { applyArtistNames } from "./queueArtistNames";

export function audioMetadataFor(media: Media) {
	const artist = media.artists
		.map((entry) => entry.name)
		.filter((name) => name !== "")
		.join(", ");
	return {
		title: media.title,
		...(artist === "" ? {} : { artist }),
		...(media.album === "" ? {} : { albumTitle: media.album }),
	};
}

// Переименование артиста не трогает id в media.artists: обновляем имена
// прямо в очереди (включая сохранённую в AsyncStorage) и метаданные
// lock screen, не перезагружая источник и не теряя позицию.
export function useAudioArtistSync(
	queueState: AudioQueueState,
	setQueueState: Dispatch<SetStateAction<AudioQueueState>>,
	current: Media | null,
	playlist: AudioPlaylist,
): void {
	const artists = useMediaArtists(queueState.items.length > 0);
	const currentIdRef = useRef<number | null>(null);

	useEffect(() => {
		if (artists.data === undefined) {
			return;
		}
		const names = new Map(
			artists.data.map((artist) => [artist.id, artist.name] as const),
		);
		setQueueState((previous) => applyArtistNames(previous, names));
	}, [artists.data, setQueueState]);

	useEffect(() => {
		currentIdRef.current = current?.id ?? null;
		if (current === null) {
			return;
		}
		const token = current.id;
		void (async () => {
			try {
				const artwork = await lockScreenArtwork(current);
				if (currentIdRef.current !== token) {
					return;
				}
				playlist.setActiveForLockScreen(
					true,
					{
						...audioMetadataFor(current),
						...(artwork === undefined ? {} : { artworkUrl: artwork }),
					},
					{
						showSeekForward: true,
						showSeekBackward: true,
						seekForwardIntervalSeconds: 10,
						seekBackwardIntervalSeconds: 10,
					},
				);
			} catch {
				// Нет разрешения/платформы — играем без lock screen.
			}
		})();
	}, [current, playlist]);
}
