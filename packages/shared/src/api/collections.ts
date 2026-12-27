import { z } from "zod";
import { type Media, type MediaType, mediaSchema } from "../core/media";
import { apiFetch } from "./client";
import { type Paged, pageQuery, parsePaged } from "./pagination";

export const collectionSchema = z.object({
	id: z.number(),
	user_id: z.number(),
	name: z.string(),
	type: z.string(),
	parent_id: z.number().nullish(),
	created_at: z.string(),
	updated_at: z.string(),
	// gorm.DeletedAt сериализуется как null (не удалена) или RFC3339-строкой.
	deleted_at: z.string().nullish(),
});

export type Collection = z.infer<typeof collectionSchema>;

export const collectionItemSchema = z.object({
	id: z.number(),
	collection_id: z.number(),
	media_id: z.number(),
	position: z.number(),
	added_at: z.string(),
});

export type CollectionItem = z.infer<typeof collectionItemSchema>;

const messageSchema = z.object({ message: z.string() });

export const collectionStatsSchema = z.object({
	subcollections: z.number(),
	items: z.number(),
});

export type CollectionStats = z.infer<typeof collectionStatsSchema>;

// Частичный успех — норма для групповых операций: часть элементов могла
// уже лежать в целевой коллекции или отсутствовать в источнике.
// Go-бэкенд сериализует nil-слайсы как null (BulkItemsResult без omitempty):
// неиспользуемые массивы приходят именно null, а не отсутствуют.
export const bulkResultSchema = z.object({
	added: z.array(z.number()).nullish(),
	moved: z.array(z.number()).nullish(),
	removed: z.array(z.number()).nullish(),
	skipped: z.array(z.number()).nullish(),
});

export type BulkResult = z.infer<typeof bulkResultSchema>;

export async function fetchCollectionsPage(
	limit?: number,
	offset?: number,
): Promise<Paged<Collection>> {
	const body = await apiFetch<unknown>(
		`/collections${pageQuery(limit, offset)}`,
	);
	return parsePaged(collectionSchema, body);
}

export async function fetchCollections(): Promise<Collection[]> {
	return (await fetchCollectionsPage()).items;
}

export async function fetchCollection(id: number): Promise<Collection> {
	const body = await apiFetch<unknown>(`/collections/${id}`);
	return collectionSchema.parse(body);
}

// Все страницы коллекций: нужны иерархии (дети/крошки) и пикерам, где
// объект может находиться за пределами первых 50.
export async function fetchAllCollections(): Promise<Collection[]> {
	const all: Collection[] = [];
	for (;;) {
		const page = await fetchCollectionsPage(200, all.length);
		all.push(...page.items);
		if (page.items.length === 0 || all.length >= page.total) {
			return all;
		}
	}
}

export async function fetchCollectionItemsPage(
	collectionId: number,
	limit?: number,
	offset?: number,
): Promise<Paged<Media>> {
	const body = await apiFetch<unknown>(
		`/collections/${collectionId}/items${pageQuery(limit, offset)}`,
	);
	return parsePaged(mediaSchema, body);
}

export async function fetchCollectionItems(
	collectionId: number,
): Promise<Media[]> {
	return (await fetchCollectionItemsPage(collectionId)).items;
}

export async function fetchCollectionStats(
	collectionId: number,
): Promise<CollectionStats> {
	const body = await apiFetch<unknown>(`/collections/${collectionId}/stats`);
	return collectionStatsSchema.parse(body);
}

export async function createCollection(
	name: string,
	type: MediaType,
): Promise<Collection> {
	const body = await apiFetch<unknown>("/collections", {
		method: "POST",
		body: JSON.stringify({ name, type }),
	});
	return collectionSchema.parse(body);
}

export async function renameCollection(
	id: number,
	name: string,
): Promise<Collection> {
	const body = await apiFetch<unknown>(`/collections/${id}`, {
		method: "PUT",
		body: JSON.stringify({ name }),
	});
	return collectionSchema.parse(body);
}

export async function deleteCollection(
	id: number,
): Promise<{ message: string }> {
	const body = await apiFetch<unknown>(`/collections/${id}`, {
		method: "DELETE",
	});
	return messageSchema.parse(body);
}

export async function addToCollection(
	collectionId: number,
	mediaId: number,
): Promise<CollectionItem> {
	const body = await apiFetch<unknown>(`/collections/${collectionId}/items`, {
		method: "POST",
		body: JSON.stringify({ media_id: mediaId }),
	});
	return collectionItemSchema.parse(body);
}

export async function bulkAddCollectionItems(
	collectionId: number,
	mediaIds: number[],
): Promise<BulkResult> {
	const body = await apiFetch<unknown>(
		`/collections/${collectionId}/items/bulk`,
		{
			method: "POST",
			body: JSON.stringify({ media_ids: mediaIds }),
		},
	);
	return bulkResultSchema.parse(body);
}

export async function moveCollectionItem(
	sourceId: number,
	toCollectionId: number,
	mediaId: number,
): Promise<CollectionItem> {
	const body = await apiFetch<unknown>(`/collections/${sourceId}/items/move`, {
		method: "POST",
		body: JSON.stringify({
			media_id: mediaId,
			to_collection_id: toCollectionId,
		}),
	});
	return collectionItemSchema.parse(body);
}

// Перенос коллекции под другого родителя (как во Flutter):
// parent_id шлём всегда — отсутствие ключа бэкенд читает как
// «не трогать», явный null переводит в корень.
export async function moveCollection(
	id: number,
	parentId: number | null,
): Promise<Collection> {
	const body = await apiFetch<unknown>(`/collections/${id}`, {
		method: "PUT",
		body: JSON.stringify({ parent_id: parentId }),
	});
	return collectionSchema.parse(body);
}

export async function removeFromCollection(
	collectionId: number,
	mediaId: number,
): Promise<{ message: string }> {
	const body = await apiFetch<unknown>(
		`/collections/${collectionId}/items/${mediaId}`,
		{
			method: "DELETE",
		},
	);
	return messageSchema.parse(body);
}

export async function bulkRemoveCollectionItems(
	collectionId: number,
	mediaIds: number[],
): Promise<BulkResult> {
	const body = await apiFetch<unknown>(`/collections/${collectionId}/items`, {
		method: "DELETE",
		body: JSON.stringify({ media_ids: mediaIds }),
	});
	return bulkResultSchema.parse(body);
}

export interface BulkMoveCollectionItemsInput {
	mediaIds: number[];
	toCollectionId: number;
}

export async function bulkMoveCollectionItems(
	collectionId: number,
	{ mediaIds, toCollectionId }: BulkMoveCollectionItemsInput,
): Promise<BulkResult> {
	const body = await apiFetch<unknown>(
		`/collections/${collectionId}/items/move/bulk`,
		{
			method: "POST",
			body: JSON.stringify({
				media_ids: mediaIds,
				to_collection_id: toCollectionId,
			}),
		},
	);
	return bulkResultSchema.parse(body);
}
