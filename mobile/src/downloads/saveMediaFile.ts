import { apiFetch, type Media } from "@flux/shared";
import * as FileSystem from "expo-file-system/legacy";
import * as Sharing from "expo-sharing";
import { Alert, Platform } from "react-native";
import { t } from "../i18n";
import { authSource, streamPath } from "../media/source";

const inFlight = new Set<number>();
let stagingCounter = 0;

function safeName(media: Media): string {
	const raw = media.filename.trim() === "" ? media.title : media.filename;
	const name = raw.replace(/[\\/:*?"<>|]+/g, "_").trim();
	return name === "" ? `media-${media.id}` : name;
}

function shareOptions(media: Media): {
	dialogTitle: string;
	mimeType?: string;
} {
	const dialogTitle = t("media.saveFile");
	// mimeType только Android: на iOS expo-sharing добавляет расширение по
	// MIME к уже существующему имени (video.mkv → video.mkv.mp4).
	if (Platform.OS !== "android") {
		return { dialogTitle };
	}
	return {
		dialogTitle,
		mimeType:
			media.type === "video"
				? "video/*"
				: media.type === "audio"
					? "audio/*"
					: "image/*",
	};
}

// «Сохранить как файл»: тянем оригинал во временный cache и отдаём в
// системный share sheet (Android — «Сохранить в Files», iOS — Files).
export async function saveMediaFile(media: Media): Promise<boolean> {
	if (inFlight.has(media.id)) {
		return false;
	}
	inFlight.add(media.id);
	const errorTitle = t("common.error");
	const cache = FileSystem.cacheDirectory;
	let staging: string | null = null;
	try {
		if (cache === null) {
			Alert.alert(errorTitle, t("media.saveError"));
			return false;
		}
		if (!(await Sharing.isAvailableAsync())) {
			Alert.alert(errorTitle, t("media.saveUnavailable"));
			return false;
		}
		// Preflight через apiFetch обновляет истёкший access-токен до
		// прямого скачивания с заголовком Authorization.
		await apiFetch<unknown>("/auth/me");
		const source = await authSource(streamPath(media.id));
		stagingCounter += 1;
		// Чистим прошлые staging-копии перед новым экспортом, а не сразу
		// после share sheet: получатель может читать файл ещё некоторое время.
		await FileSystem.deleteAsync(`${cache}flux-save`, {
			idempotent: true,
		}).catch(() => undefined);
		staging = `${cache}flux-save/${Date.now()}-${stagingCounter}/`;
		await FileSystem.makeDirectoryAsync(staging, { intermediates: true });
		const target = `${staging}${safeName(media)}`;
		const result = await FileSystem.downloadAsync(source.uri, target, {
			headers: source.headers,
		});
		// downloadAsync (legacy) резолвится и на 4xx/5xx: без проверки статуса
		// в share sheet ушло бы JSON/HTML-тело ошибки под именем видео.
		if (result.status < 200 || result.status >= 300) {
			throw new Error(`download failed: ${result.status}`);
		}
		await Sharing.shareAsync(target, shareOptions(media));
		return true;
	} catch {
		Alert.alert(errorTitle, t("media.saveError"));
		return false;
	} finally {
		inFlight.delete(media.id);
	}
}
