import { type Lyrics, lyricsSchema } from "@flux/shared";

// Кеш текста и перевода для офлайна: на скачанных треках сеть недоступна,
// а Flutter-клиент такие тексты кешировал. Снимок версионирован, чтобы
// смена формата не ломала восстановление.
export const LYRICS_CACHE_SCHEMA_VERSION = 1;

export function lyricsCacheKey(mediaId: number): string {
	return `flux.lyrics.${mediaId}`;
}

interface SerializedLyrics {
	version: number;
	lyrics: Lyrics;
}

export function serializeLyricsCache(lyrics: Lyrics): string {
	const payload: SerializedLyrics = {
		version: LYRICS_CACHE_SCHEMA_VERSION,
		lyrics,
	};
	return JSON.stringify(payload);
}

// Битый JSON, несовпавшая версия или невалидная запись — null: лучше
// показать «текста нет», чем упасть на восстановлении.
export function parseLyricsCache(
	raw: string | null | undefined,
): Lyrics | null {
	if (raw === null || raw === undefined || raw === "") {
		return null;
	}
	let data: unknown;
	try {
		data = JSON.parse(raw) as unknown;
	} catch {
		return null;
	}
	if (typeof data !== "object" || data === null || Array.isArray(data)) {
		return null;
	}
	const record = data as Record<string, unknown>;
	if (record.version !== LYRICS_CACHE_SCHEMA_VERSION) {
		return null;
	}
	const parsed = lyricsSchema.safeParse(record.lyrics);
	return parsed.success ? parsed.data : null;
}

// Есть ли в записи что показывать: пустой кеш смысла хранить нет.
export function hasCacheableLyrics(lyrics: Lyrics | null): boolean {
	if (lyrics === null) {
		return false;
	}
	return (
		lyrics.lyrics_text.trim() !== "" ||
		lyrics.translation.trim() !== "" ||
		lyrics.sync_data.trim() !== ""
	);
}
