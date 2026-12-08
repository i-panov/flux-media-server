import {
	MAX_UPLOAD_BYTES,
	UPLOAD_POLL_INTERVAL_MS,
	type UploadJob,
} from "@flux/shared";
import { useQueryClient } from "@tanstack/react-query";
import pLimit from "p-limit";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { ApiError, apiFetch } from "../../api/client";
import {
	cancelUploadJob,
	enqueueUpload,
	fetchUploadJob,
	type UploadType,
} from "../../api/upload";

const POLL_INTERVAL_MS = UPLOAD_POLL_INTERVAL_MS;
// Сетевой поллинг: сколько подряд идущих сбоев fetchUploadJob терпим,
// прежде чем признать задание умершим.
const MAX_POLL_NETWORK_RETRIES = 8;
// Потолок одной backoff-паузы между опросами после сетевого сбоя.
const MAX_POLL_BACKOFF_MS = 10_000;
// Сервер буферизует тело загрузки целиком в RAM: десятки параллельных
// файлов могут положить инстанс. Слот держится только на время POST.
const MAX_PARALLEL_UPLOADS = 2;

export type ItemStatus =
	| "queued"
	| "uploading"
	| "processing"
	| "done"
	| "error"
	| "duplicate"
	| "cancelled";

export type UploadTarget =
	| { kind: "standalone" }
	| { kind: "series"; workID: number; seasonID: number; episodeNumber?: number }
	| { kind: "film_series"; workID: number }
	| { kind: "franchise"; franchiseID: number };

export interface QueueItem {
	key: string;
	file: File;
	type: UploadType;
	status: ItemStatus;
	progress: number | null;
	error: string;
	duplicate: { id: number; title: string } | null;
	job: { id: number; kind: "upload" | "transcode" } | null;
	// Не удалось положить готовый файл в выбранную коллекцию
	// (сам файл загружен): текст ошибки для строки элемента.
	collectionError: string;
}

interface PipelineContext {
	item: QueueItem;
	force: boolean;
	token: number;
	limit: ReturnType<typeof pLimit>;
	shouldAbort: () => boolean;
	isCurrent: () => boolean;
	update: (patch: Partial<QueueItem>) => void;
	invalidateList: (type: UploadType) => void;
	addToCollection: (mediaId: number) => Promise<string>;
	addToTarget: (mediaId: number) => Promise<string>;
	rememberJob: (job: NonNullable<QueueItem["job"]>) => void;
	forgetJob: () => void;
}

function sleep(ms: number): Promise<void> {
	return new Promise((resolve) => {
		setTimeout(resolve, ms);
	});
}

// POST под лимитером, затем независимый поллинг серверной обработки.
// Слот освобождается сразу после enqueue: зависший transcode не стопит
// загрузку следующих файлов (лимитер держит только POST-фазу).
async function runUploadPipeline(ctx: PipelineContext): Promise<void> {
	const job = await ctx.limit(async (): Promise<QueueItem["job"]> => {
		if (ctx.shouldAbort()) {
			return null;
		}
		ctx.update({ status: "uploading" });
		const enqueued = await enqueueUpload(
			ctx.item.file,
			ctx.item.type,
			ctx.force,
		);
		if (ctx.shouldAbort()) {
			// Отменили, пока запрос летел: задание на сервере всё же
			// создано — гасим его.
			void cancelUploadJob(enqueued.jobType, enqueued.jobId).catch(
				() => undefined,
			);
			return null;
		}
		const next: NonNullable<QueueItem["job"]> = {
			id: enqueued.jobId,
			kind: enqueued.jobType,
		};
		ctx.rememberJob(next);
		ctx.update({ status: "processing", job: next });
		return next;
	});
	if (job !== null) {
		await pollJob(ctx, job);
	}
}

// pollJob доводит уже поставленное задание до терминального статуса.
// Вынесен отдельно: сбой сети на поллинге повторяется опросом того же
// job_id, а не повторной заливкой файла.
// Сетевые сбои fetchUploadJob — транзиентны: повторяем с экспоненциальным
// backoff без джиттера (cap попыток — MAX_POLL_NETWORK_RETRIES). Серверные
// терминальные статусы (done/duplicate/error/cancelled) обрабатываются
// без изменений и ретраев не требуют.
// Экспорт — для unit-теста backoff (замоканный fetchUploadJob).
export async function pollJob(
	ctx: PipelineContext,
	job: NonNullable<QueueItem["job"]>,
): Promise<void> {
	let networkRetries = 0;
	while (true) {
		let status: UploadJob;
		try {
			status = await fetchUploadJob(job.kind, job.id);
		} catch {
			if (!ctx.isCurrent()) {
				return;
			}
			networkRetries += 1;
			if (networkRetries > MAX_POLL_NETWORK_RETRIES) {
				ctx.forgetJob();
				ctx.update({ status: "error", progress: null, error: "" });
				return;
			}
			await sleep(
				Math.min(
					POLL_INTERVAL_MS * 2 ** (networkRetries - 1),
					MAX_POLL_BACKOFF_MS,
				),
			);
			if (!ctx.isCurrent()) {
				// Отменили во время backoff: выходим без update — UI уже
				// переведён в cancelled отменяющим действием.
				return;
			}
			continue;
		}
		if (!ctx.isCurrent()) {
			return;
		}
		networkRetries = 0;
		const progress =
			typeof status.progress === "number" ? status.progress : null;
		if (status.status === "done") {
			const mediaId = status.media?.id ?? null;
			const collectionError =
				mediaId === null ? "" : await ctx.addToCollection(mediaId);
			const targetError =
				mediaId === null ? "" : await ctx.addToTarget(mediaId);
			ctx.forgetJob();
			ctx.update({
				status: "done",
				progress: 100,
				collectionError: [collectionError, targetError]
					.filter(Boolean)
					.join(" "),
			});
			ctx.invalidateList(ctx.item.type);
			return;
		}
		if (status.status === "duplicate") {
			ctx.forgetJob();
			ctx.update({
				status: "duplicate",
				progress: null,
				duplicate: status.duplicate ?? null,
			});
			return;
		}
		if (status.status === "error" || status.status === "cancelled") {
			ctx.forgetJob();
			ctx.update({
				status: status.status === "cancelled" ? "cancelled" : "error",
				progress: null,
				error: status.error ?? "",
			});
			return;
		}
		ctx.update({ status: "processing", progress });
		await sleep(POLL_INTERVAL_MS);
	}
}

// Очередь загрузок: каждый файл независим, ответы устаревших попыток
// отсекаются тикетом (отмена/повтор/force).
// targetCollectionId — коллекция экрана: готовый файл кладётся в неё
// сразу, выбор читается на старте обработки.
// eslint-disable-next-line max-lines-per-function -- очередь и назначение каталога.
export function useUploadQueue(
	type: UploadType,
	targetCollectionId: number | null,
	target: UploadTarget = { kind: "standalone" },
) {
	const queryClient = useQueryClient();
	const { t } = useTranslation();
	const [items, setItems] = useState<QueueItem[]>([]);
	const counter = useRef(0);
	const tokens = useRef(new Map<string, number>());
	const cancelledKeys = useRef(new Set<string>());
	const activeKeys = useRef(new Set<string>());
	const stopped = useRef(false);
	const limit = useRef<ReturnType<typeof pLimit> | null>(null);
	if (limit.current === null) {
		limit.current = pLimit(MAX_PARALLEL_UPLOADS);
	}
	// Поставленные серверные задания: сбой поллинга повторяется опросом
	// этого же job_id, а не повторной заливкой файла.
	const jobs = useRef(new Map<string, NonNullable<QueueItem["job"]>>());

	const updateItem = (key: string, patch: Partial<QueueItem>) => {
		setItems((prev) =>
			prev.map((item) => (item.key === key ? { ...item, ...patch } : item)),
		);
	};

	const bumpToken = (key: string): number => {
		const next = (tokens.current.get(key) ?? 0) + 1;
		tokens.current.set(key, next);
		return next;
	};

	const isCurrent = (key: string, token: number) =>
		tokens.current.get(key) === token;

	const invalidateList = (uploadType: UploadType) => {
		void queryClient.invalidateQueries({ queryKey: ["media", uploadType] });
		void queryClient.invalidateQueries({ queryKey: ["collections"] });
		void queryClient.invalidateQueries({ queryKey: ["favorites"] });
		void queryClient.invalidateQueries({ queryKey: ["progress"] });
	};

	const addToTarget = async (mediaId: number): Promise<string> => {
		if (target.kind === "standalone") return "";
		try {
			if (target.kind === "series") {
				await apiFetch(`/seasons/${target.seasonID}/items`, {
					method: "POST",
					body: JSON.stringify({
						media_id: mediaId,
						episode_number: target.episodeNumber,
					}),
				});
			} else if (target.kind === "film_series") {
				await apiFetch(`/works/${target.workID}/items`, {
					method: "POST",
					body: JSON.stringify({ media_id: mediaId }),
				});
			} else {
				await apiFetch(`/franchises/${target.franchiseID}/entries`, {
					method: "POST",
					body: JSON.stringify({ media_id: mediaId }),
				});
			}
			void queryClient.invalidateQueries({ queryKey: ["works"] });
			void queryClient.invalidateQueries({ queryKey: ["franchises"] });
			void queryClient.invalidateQueries({ queryKey: ["media"] });
			return "";
		} catch (error) {
			return error instanceof ApiError && error.message !== ""
				? error.message
				: t("upload.collectionErrorFallback");
		}
	};

	const addToCollection = async (mediaId: number): Promise<string> => {
		if (targetCollectionId === null) {
			return "";
		}
		try {
			await apiFetch<unknown>(`/collections/${targetCollectionId}/items`, {
				method: "POST",
				body: JSON.stringify({ media_id: mediaId }),
			});
			void queryClient.invalidateQueries({
				queryKey: ["collections", targetCollectionId, "items"],
			});
			return "";
		} catch (error) {
			return error instanceof ApiError && error.message !== ""
				? error.message
				: t("upload.collectionErrorFallback");
		}
	};

	const makeContext = (
		item: QueueItem,
		force: boolean,
		token: number,
		limit: ReturnType<typeof pLimit>,
	): PipelineContext => ({
		item,
		force,
		token,
		limit,
		shouldAbort: () =>
			stopped.current ||
			cancelledKeys.current.has(item.key) ||
			!isCurrent(item.key, token),
		isCurrent: () => isCurrent(item.key, token),
		update: (patch) => updateItem(item.key, patch),
		invalidateList,
		addToCollection,
		addToTarget,
		rememberJob: (job) => jobs.current.set(item.key, job),
		forgetJob: () => jobs.current.delete(item.key),
	});

	const processItem = async (item: QueueItem, force: boolean) => {
		if (
			stopped.current ||
			cancelledKeys.current.has(item.key) ||
			activeKeys.current.has(item.key)
		) {
			return;
		}
		// Проверка на входе, а не только в addFiles: retry/force тоже не
		// должны заливать заведомо непроходной файл.
		if (item.file.size > MAX_UPLOAD_BYTES) {
			updateItem(item.key, {
				status: "error",
				progress: null,
				error: t("upload.tooLarge", {
					size: Math.round(MAX_UPLOAD_BYTES / 1024 ** 3),
				}),
			});
			return;
		}
		activeKeys.current.add(item.key);
		const token = bumpToken(item.key);
		updateItem(item.key, {
			status: "queued",
			progress: null,
			error: "",
			duplicate: null,
			job: null,
			collectionError: "",
		});
		try {
			const currentLimit = limit.current;
			if (currentLimit === null) {
				return;
			}
			await runUploadPipeline(makeContext(item, force, token, currentLimit));
		} catch (error) {
			if (!isCurrent(item.key, token)) {
				return;
			}
			updateItem(item.key, {
				status: "error",
				progress: null,
				error: error instanceof ApiError ? error.message : "",
			});
		} finally {
			activeKeys.current.delete(item.key);
		}
	};

	// Повтор после сбоя: если задание уже поставлено, продолжаем опрос,
	// не переливая файл заново.
	const resumeItem = async (item: QueueItem) => {
		const job = jobs.current.get(item.key);
		if (job === undefined) {
			await processItem(item, false);
			return;
		}
		if (
			stopped.current ||
			cancelledKeys.current.has(item.key) ||
			activeKeys.current.has(item.key)
		) {
			return;
		}
		activeKeys.current.add(item.key);
		const token = bumpToken(item.key);
		updateItem(item.key, {
			status: "processing",
			progress: null,
			error: "",
			duplicate: null,
			job,
			collectionError: "",
		});
		try {
			const currentLimit = limit.current;
			if (currentLimit === null) {
				return;
			}
			await pollJob(makeContext(item, false, token, currentLimit), job);
		} catch (error) {
			if (!isCurrent(item.key, token)) {
				return;
			}
			updateItem(item.key, {
				status: "error",
				progress: null,
				error: error instanceof ApiError ? error.message : "",
			});
		} finally {
			activeKeys.current.delete(item.key);
		}
	};

	const addFiles = (files: File[] | null) => {
		if (files === null || files.length === 0) {
			return;
		}
		const created: QueueItem[] = files.map((file) => {
			counter.current += 1;
			return {
				key: `${counter.current}-${file.name}`,
				file,
				type,
				status: "queued",
				progress: null,
				error: "",
				duplicate: null,
				job: null,
				collectionError: "",
			};
		});
		setItems((prev) => [...created, ...prev]);
		for (const item of created) {
			void processItem(item, false);
		}
	};

	const cancelItem = (item: QueueItem) => {
		cancelledKeys.current.add(item.key);
		jobs.current.delete(item.key);
		bumpToken(item.key);
		if (item.job !== null) {
			void cancelUploadJob(item.job.kind, item.job.id).catch(() => undefined);
		}
		updateItem(item.key, { status: "cancelled", progress: null });
	};

	const removeItem = (item: QueueItem) => {
		cancelledKeys.current.add(item.key);
		jobs.current.delete(item.key);
		bumpToken(item.key);
		// Убранная строка не должна оставлять висящий серверный джоб.
		if (item.job !== null) {
			void cancelUploadJob(item.job.kind, item.job.id).catch(() => undefined);
		}
		setItems((prev) => prev.filter((row) => row.key !== item.key));
	};

	const retryItem = (item: QueueItem) => {
		cancelledKeys.current.delete(item.key);
		void resumeItem(item);
	};

	const forceItem = (item: QueueItem) => {
		cancelledKeys.current.delete(item.key);
		// Force — осознанная повторная заливка: старое задание не опрашиваем.
		jobs.current.delete(item.key);
		void processItem(item, true);
	};

	// Уход со страницы: новые заливки не начинаем, поллинг старых
	// прекращаем тикетами. Серверные задания не отменяем.
	useEffect(() => {
		// StrictMode в dev прогоняет setup→cleanup→setup: сбрасываем флаг,
		// иначе после первого cleanup очередь навсегда «остановлена».
		stopped.current = false;
		const tokenMap = tokens.current;
		return () => {
			stopped.current = true;
			for (const key of tokenMap.keys()) {
				tokenMap.set(key, (tokenMap.get(key) ?? 0) + 1);
			}
		};
	}, []);

	const busy = items.some(
		(item) =>
			item.status === "queued" ||
			item.status === "uploading" ||
			item.status === "processing",
	);

	return {
		items,
		addFiles,
		cancelItem,
		removeItem,
		retryItem,
		forceItem,
		busy,
	};
}
