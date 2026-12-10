// Скорость видео в обычном (не ТВ) режиме: паритет с mobile.
// Выбор запоминается локально и переиспользуется на следующем видео.
const VIDEO_RATE_KEY = "flux.video.rate";

export const VIDEO_RATES = ["0.5", "0.75", "1", "1.25", "1.5", "2"] as const;

export function initialVideoRate(): string {
	try {
		const stored = localStorage.getItem(VIDEO_RATE_KEY);
		return stored !== null &&
			(VIDEO_RATES as readonly string[]).includes(stored)
			? stored
			: "1";
	} catch {
		// Приватный режим/запрет storage: скорость по умолчанию.
		return "1";
	}
}

export function persistVideoRate(value: string): void {
	try {
		localStorage.setItem(VIDEO_RATE_KEY, value);
	} catch {
		// storage недоступен — скорость всё равно применится в сессии.
	}
}
