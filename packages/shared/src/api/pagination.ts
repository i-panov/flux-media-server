import { z } from "zod";

// Постраничный конверт бэкенда (response.Paginated). Растущие списки
// отдают его вместо голых массивов; старые серверы ещё могут отдать
// массив — parsePaged принимает обе формы, чтобы клиент не ломался на
// смешанных версиях.
export interface Paged<T> {
	items: T[];
	total: number;
	limit: number;
	offset: number;
}

export function pagedSchema<S extends z.ZodTypeAny>(item: S) {
	return z.object({
		items: z.array(item),
		total: z.number(),
		limit: z.number(),
		offset: z.number(),
	});
}

export function parsePaged<S extends z.ZodTypeAny>(
	item: S,
	body: unknown,
): Paged<z.infer<S>> {
	if (Array.isArray(body)) {
		const items = z.array(item).parse(body);
		return { items, total: items.length, limit: items.length, offset: 0 };
	}
	return pagedSchema(item).parse(body);
}

// pageQuery собирает ?limit=&offset= для функций, принимающих страницу.
export function pageQuery(limit?: number, offset?: number): string {
	const params = new URLSearchParams();
	if (limit !== undefined) params.set("limit", String(limit));
	if (offset !== undefined) params.set("offset", String(offset));
	const query = params.toString();
	return query ? `?${query}` : "";
}
