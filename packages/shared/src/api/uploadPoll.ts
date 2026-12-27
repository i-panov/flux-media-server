// Повторяющийся опрос статуса серверного задания с терпимостью к
// транзиентным сетевым сбоям. Общий для web и mobile: один сбой опроса
// не должен отменять задание и заставлять загружать файл заново.

export const UPLOAD_POLL_MAX_NETWORK_RETRIES = 8;
export const UPLOAD_POLL_MAX_BACKOFF_MS = 10_000;

export type PollUploadResult<T> =
	| { kind: "value"; value: T }
	| { kind: "exhausted"; error: unknown }
	| { kind: "stopped" };

export interface PollUploadOptions<T> {
	intervalMs: number;
	maxRetries?: number;
	maxBackoffMs?: number;
	isTerminal: (value: T) => boolean;
	shouldStop?: () => boolean;
}

function defaultSleep(ms: number): Promise<void> {
	return new Promise((resolve) => {
		setTimeout(resolve, ms);
	});
}

export async function pollUploadStatus<T>(
	fetchOnce: () => Promise<T>,
	options: PollUploadOptions<T>,
): Promise<PollUploadResult<T>> {
	const maxRetries = options.maxRetries ?? UPLOAD_POLL_MAX_NETWORK_RETRIES;
	const maxBackoff = options.maxBackoffMs ?? UPLOAD_POLL_MAX_BACKOFF_MS;
	const stopped = () => options.shouldStop?.() === true;
	let networkRetries = 0;

	for (;;) {
		if (stopped()) {
			return { kind: "stopped" };
		}
		let value: T;
		try {
			value = await fetchOnce();
		} catch (error) {
			if (stopped()) {
				return { kind: "stopped" };
			}
			networkRetries += 1;
			if (networkRetries > maxRetries) {
				return { kind: "exhausted", error };
			}
			await defaultSleep(
				Math.min(options.intervalMs * 2 ** (networkRetries - 1), maxBackoff),
			);
			if (stopped()) {
				return { kind: "stopped" };
			}
			continue;
		}
		if (stopped()) {
			return { kind: "stopped" };
		}
		networkRetries = 0;
		if (options.isTerminal(value)) {
			return { kind: "value", value };
		}
		await defaultSleep(options.intervalMs);
	}
}
