import { getApiConfig, type Media } from "@flux/shared";
import * as FileSystem from "expo-file-system/legacy";
import { authSource, coverPath } from "../media/source";

function originKey(baseUrl: string): string {
	let hash = 0x811c9dc5;
	for (let index = 0; index < baseUrl.length; index += 1) {
		hash ^= baseUrl.charCodeAt(index);
		hash = Math.imul(hash, 0x01000193);
	}
	return (hash >>> 0).toString(36);
}

// `cacheDirectory` всегда завершается слэшем на iOS/Android; страховка на
// случай кастомной реализации FileSystem в тестах/будущих версиях.
function joinCache(cache: string, file: string): string {
	return cache.endsWith("/") ? `${cache}${file}` : `${cache}/${file}`;
}

// Системный плеер не умеет отправлять Bearer. Скачиваем обложку в cache
// и отдаём ему локальный file:// URL; ошибки не должны ломать playback.
// URL всегда обновляем (обложка могла измениться), в имя входит origin
// сервера, чтобы кэш не смешивался между серверами/сессиями; при ошибке
// оставляем предыдущую удачную копию, если она есть.
export async function lockScreenArtwork(
	media: Media,
): Promise<string | undefined> {
	if (!media.has_cover) return undefined;
	const cache = FileSystem.cacheDirectory;
	if (cache === null) return undefined;
	const key = originKey(getApiConfig().baseUrl);
	const target = joinCache(cache, `flux-lock-cover-${key}-${media.id}.jpg`);
	const temp = `${target}.tmp`;
	try {
		const source = await authSource(coverPath(media.id));
		const result = await FileSystem.downloadAsync(source.uri, temp, {
			headers: source.headers,
		});
		if (result.status < 200 || result.status >= 300) {
			await FileSystem.deleteAsync(temp, { idempotent: true }).catch(
				() => undefined,
			);
			const info = await FileSystem.getInfoAsync(target).catch(() => null);
			return info?.exists === true ? target : undefined;
		}
		await FileSystem.deleteAsync(target, { idempotent: true }).catch(
			() => undefined,
		);
		await FileSystem.moveAsync({ from: temp, to: target });
		return target;
	} catch {
		await FileSystem.deleteAsync(temp, { idempotent: true }).catch(
			() => undefined,
		);
		return undefined;
	}
}
