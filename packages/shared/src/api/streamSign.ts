import { z } from "zod";
import { apiFetch } from "./client";

const signedStreamSchema = z.object({
	media_id: z.number(),
	url: z.string(),
	expires_at: z.number(),
});

const signedStreamsSchema = z.object({
	items: z.array(signedStreamSchema),
});

export interface SignedStream {
	readonly url: string;
	readonly expiresAt: number;
}

export async function signStreams(
	mediaIds: readonly number[],
): Promise<Record<number, SignedStream>> {
	const unique = [
		...new Set(mediaIds.filter((id) => Number.isInteger(id) && id > 0)),
	];
	if (unique.length === 0) {
		return {};
	}
	const body = await apiFetch<unknown>("/media/stream-sign", {
		method: "POST",
		body: JSON.stringify({ media_ids: unique }),
	});
	const parsed = signedStreamsSchema.parse(body);
	const result: Record<number, SignedStream> = {};
	for (const item of parsed.items) {
		result[item.media_id] = {
			url: item.url,
			expiresAt: item.expires_at,
		};
	}
	return result;
}
