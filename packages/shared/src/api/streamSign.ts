import { z } from "zod";
import { apiFetch } from "./client";

// Backend принимает не больше 8 id за запрос (maxStreamSignBatch), поэтому
// клиент режет произвольный список на чанки и склеивает ответы.
export const MAX_SIGN_STREAMS_BATCH = 8;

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

// Partial: backend пропускает несуществующие/удалённые media id, поэтому
// ключа в результате может не быть (Record<number, ...> это скрывал).
export async function signStreams(
	mediaIds: readonly number[],
): Promise<Partial<Record<number, SignedStream>>> {
	const unique = [
		...new Set(mediaIds.filter((id) => Number.isInteger(id) && id > 0)),
	];
	if (unique.length === 0) {
		return {};
	}
	const result: Partial<Record<number, SignedStream>> = {};
	for (
		let offset = 0;
		offset < unique.length;
		offset += MAX_SIGN_STREAMS_BATCH
	) {
		const chunk = unique.slice(offset, offset + MAX_SIGN_STREAMS_BATCH);
		const body = await apiFetch<unknown>("/media/stream-sign", {
			method: "POST",
			body: JSON.stringify({ media_ids: chunk }),
		});
		const parsed = signedStreamsSchema.parse(body);
		for (const item of parsed.items) {
			result[item.media_id] = {
				url: item.url,
				expiresAt: item.expires_at,
			};
		}
	}
	return result;
}
