import type { Media } from "../../core/media";

const HAS_EXTENSION = /\.[a-z0-9]{1,8}$/i;
const UNSAFE_FILENAME = /[\\/:*?"<>|]+/g;

const FALLBACK_EXTENSION: Readonly<Record<string, string>> = {
	video: ".mp4",
	audio: ".mp3",
	image: ".jpg",
};

// Имя файла для атрибута download: backend обычно отдаёт filename с
// расширением, но старые/неполные ответы и фикстуры могут его не иметь.
// Тогда fallback — title (или media-<id>) с расширением по типу, чтобы
// браузер не сохранил файл как «stream» без расширения.
export function downloadFilename(media: Media): string {
	const raw = media.filename.trim();
	if (raw !== "") {
		return raw;
	}
	const base =
		media.title.trim().replace(UNSAFE_FILENAME, "_").trim() ||
		`media-${media.id}`;
	if (HAS_EXTENSION.test(base)) {
		return base;
	}
	return `${base}${FALLBACK_EXTENSION[media.type] ?? ""}`;
}
