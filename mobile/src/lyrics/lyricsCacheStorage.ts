import type { Lyrics } from "@flux/shared";
import AsyncStorage from "@react-native-async-storage/async-storage";
import {
	hasCacheableLyrics,
	lyricsCacheKey,
	parseLyricsCache,
	serializeLyricsCache,
} from "./lyricsCache";

// Тонкая обёртка над AsyncStorage: сериализация и разбор — чистые функции
// (проверяются в Node), здесь только I/O. Ошибки хранилища не должны
// ломать плеер: недоступный кеш — это просто отсутствие кеша.
export async function readCachedLyrics(
	mediaId: number,
): Promise<Lyrics | null> {
	try {
		const raw = await AsyncStorage.getItem(lyricsCacheKey(mediaId));
		return parseLyricsCache(raw);
	} catch {
		return null;
	}
}

export async function writeCachedLyrics(
	mediaId: number,
	lyrics: Lyrics | null,
): Promise<void> {
	try {
		if (!hasCacheableLyrics(lyrics)) {
			await AsyncStorage.removeItem(lyricsCacheKey(mediaId));
			return;
		}
		await AsyncStorage.setItem(
			lyricsCacheKey(mediaId),
			serializeLyricsCache(lyrics as Lyrics),
		);
	} catch {
		// Кеш — оптимизация, а не источник правды.
	}
}
