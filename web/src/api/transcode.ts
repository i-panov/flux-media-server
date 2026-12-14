import { type Paged, pageQuery, parsePaged } from "@flux/shared";
import {
	useInfiniteQuery,
	useMutation,
	useQuery,
	useQueryClient,
} from "@tanstack/react-query";
import { z } from "zod";
import { apiFetch } from "./client";

const transcodeItemSchema = z.object({
	id: z.number(),
	status: z.string(),
	progress: z.number(),
	speed: z.number(),
	eta_seconds: z.number(),
	error: z.string().nullish(),
	filename: z.string(),
	media_id: z.number(),
});

export type TranscodeItem = z.infer<typeof transcodeItemSchema>;

// Постраничный конверт (response.Paginated); голый массив — старые
// серверы. UI пока показывает первую страницу.
const transcodesSchema = z
	.union([
		z.array(transcodeItemSchema),
		z.object({ items: z.array(transcodeItemSchema) }),
	])
	.transform((body) => (Array.isArray(body) ? body : body.items));

const transcodeStatusSchema = z.object({
	id: z.number(),
	status: z.string(),
	error: z.string().nullish(),
	media: z.unknown().nullish(),
	progress: z.number().nullish(),
	speed: z.number().nullish(),
	eta_seconds: z.number().nullish(),
});

export type TranscodeStatus = z.infer<typeof transcodeStatusSchema>;

async function listTranscodesPage(
	signal?: AbortSignal,
	limit?: number,
	offset?: number,
): Promise<Paged<TranscodeItem>> {
	return parsePaged(
		transcodeItemSchema,
		await apiFetch<unknown>(`/admin/transcodes${pageQuery(limit, offset)}`, {
			signal,
		}),
	);
}

export async function listTranscodes(
	signal?: AbortSignal,
): Promise<TranscodeItem[]> {
	const body = await apiFetch<unknown>("/admin/transcodes", { signal });
	return transcodesSchema.parse(body);
}

export async function getTranscodeStatus(id: number): Promise<TranscodeStatus> {
	const body = await apiFetch<unknown>(`/media/transcodes/${id}`);
	return transcodeStatusSchema.parse(body);
}

export async function cancelTranscode(id: number): Promise<void> {
	await apiFetch<unknown>(`/media/transcodes/${id}`, { method: "DELETE" });
}

export function isTranscodeActive(status: string): boolean {
	return status === "queued" || status === "processing";
}

export function useTranscodesQuery(options?: { enabled?: boolean }) {
	return useQuery({
		queryKey: ["admin", "transcodes"],
		queryFn: ({ signal }) => listTranscodes(signal),
		retry: false,
		refetchOnWindowFocus: false,
		refetchInterval: (query) =>
			(query.state.data ?? []).some((item) => isTranscodeActive(item.status))
				? 2000
				: false,
		enabled: options?.enabled ?? true,
	});
}

export function useTranscodesInfinite(options?: { enabled?: boolean }) {
	return useInfiniteQuery({
		queryKey: ["admin", "transcodes", "infinite"],
		queryFn: ({ pageParam }) => listTranscodesPage(undefined, pageParam),
		enabled: options?.enabled ?? true,
		initialPageParam: 0,
		getNextPageParam: (lastPage) =>
			lastPage.offset + lastPage.items.length < lastPage.total
				? lastPage.offset + lastPage.items.length
				: undefined,
		retry: false,
		refetchOnWindowFocus: false,
		refetchInterval: (query) =>
			(query.state.data?.pages.flatMap((page) => page.items) ?? []).some(
				(item) => isTranscodeActive(item.status),
			)
				? 2000
				: false,
	});
}

export function useCancelTranscode() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (id: number) => cancelTranscode(id),
		onSuccess: () => {
			void queryClient.invalidateQueries({ queryKey: ["admin", "transcodes"] });
		},
	});
}
