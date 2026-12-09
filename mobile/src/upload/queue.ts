// Чистые правила очереди загрузок: лимит параллельных POST и подписи
// прогресса. Вынесены из хука, чтобы проверяться в Node без React Native.

// Backend буферизует тело загрузки в RAM: десятки параллельных файлов
// могут положить инстанс. Слот держится только на время POST, поллинг
// серверной обработки идёт вне лимита.
export const MAX_PARALLEL_UPLOADS = 2;

export type UploadItemStatus =
	| "queued"
	| "uploading"
	| "processing"
	| "done"
	| "error"
	| "cancelled";

export interface UploadSemaphore {
	/** Сколько слотов занято прямо сейчас. */
	readonly active: number;
	/** Сколько задач ждёт свободный слот. */
	readonly pending: number;
	/** Ждёт слот и возвращает идемпотентный release. */
	acquire(): Promise<() => void>;
}

// Семафор FIFO: освободившийся слот получает самая ранняя ожидающая
// загрузка, а не случайная. Это важно для очереди из нескольких файлов:
// прогресс стартует по порядку выбора.
export function createUploadSemaphore(
	limit: number = MAX_PARALLEL_UPLOADS,
): UploadSemaphore {
	if (!Number.isInteger(limit) || limit <= 0) {
		throw new Error("Upload concurrency limit must be a positive integer");
	}
	const waiters: (() => void)[] = [];
	let active = 0;

	const admit = (): (() => void) => {
		active += 1;
		let released = false;
		return () => {
			if (released) {
				return;
			}
			released = true;
			active -= 1;
			const next = waiters.shift();
			if (next !== undefined) {
				next();
			}
		};
	};

	return {
		get active() {
			return active;
		},
		get pending() {
			return waiters.length;
		},
		acquire: () => {
			if (active < limit) {
				return Promise.resolve(admit());
			}
			return new Promise<() => void>((resolve) => {
				waiters.push(() => resolve(admit()));
			});
		},
	};
}

export function isActiveUploadStatus(status: UploadItemStatus): boolean {
	return (
		status === "queued" || status === "uploading" || status === "processing"
	);
}

// Человеческая подпись прогресса для строки очереди; null — сервер пока
// не сообщает прогресс (upload/transcode ещё не начался).
export function formatUploadProgress(
	progress: number | null | undefined,
): string {
	if (progress === null || progress === undefined) {
		return "—";
	}
	if (!Number.isFinite(progress)) {
		return "—";
	}
	const percent = Math.min(100, Math.max(0, Math.round(progress)));
	return `${percent}%`;
}

export interface UploadBatchStats {
	readonly total: number;
	readonly done: number;
	readonly active: number;
	/** Средний прогресс активных файлов; null — сервер ещё не сообщает. */
	readonly percent: number | null;
}

// Сводка пачки для системного уведомления: сколько всего, сколько готово,
// сколько в работе и средний прогресс активных.
export function uploadBatchStats(
	items: readonly {
		readonly status: UploadItemStatus;
		readonly progress: number | null;
	}[],
): UploadBatchStats {
	let done = 0;
	let active = 0;
	let progressSum = 0;
	let progressKnown = 0;
	for (const item of items) {
		if (isActiveUploadStatus(item.status)) {
			active += 1;
			if (item.progress !== null && Number.isFinite(item.progress)) {
				progressSum += Math.min(100, Math.max(0, item.progress));
				progressKnown += 1;
			}
		} else if (
			item.status === "done" ||
			item.status === "error" ||
			item.status === "cancelled"
		) {
			done += 1;
		}
	}
	return {
		total: items.length,
		done,
		active,
		percent:
			progressKnown === 0 ? null : Math.round(progressSum / progressKnown),
	};
}
