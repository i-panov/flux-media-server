import {
	ApiError,
	type EnqueuedUpload,
	parseEnqueueResponse,
	parseUploadJob,
	type UploadJob,
	type UploadType,
	uploadJobPath,
} from "@flux/shared";
import { apiFetch } from "./client";

export type { UploadType };

export async function enqueueUpload(
	file: File,
	type: UploadType,
	force = false,
): Promise<EnqueuedUpload> {
	const form = new FormData();
	form.set("file", file);
	form.set("media_type", type);
	if (force) {
		form.set("force", "true");
	}
	const post = () =>
		apiFetch<unknown>("/media/upload", { method: "POST", body: form });
	try {
		return parseEnqueueResponse(await post(), type);
	} catch (error) {
		// Истёкший access-токен заставляет HeaderReceived применить узкий
		// лимит тела -> 413 до хендлера. Лёгкий /auth/me обновит куку.
		if (error instanceof ApiError && error.status === 413) {
			await apiFetch<unknown>("/auth/me");
			return parseEnqueueResponse(await post(), type);
		}
		throw error;
	}
}

export async function fetchUploadJob(
	jobType: "upload" | "transcode",
	jobId: number,
): Promise<UploadJob> {
	const body = await apiFetch<unknown>(uploadJobPath(jobType, jobId));
	return parseUploadJob(body);
}

export async function cancelUploadJob(
	jobType: "upload" | "transcode",
	jobId: number,
): Promise<void> {
	await apiFetch<unknown>(uploadJobPath(jobType, jobId), {
		method: "DELETE",
	});
}
