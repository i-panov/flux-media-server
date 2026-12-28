import {
	addEpisode,
	addFilm,
	addFranchiseEntry,
	type CatalogFranchise,
	type CatalogWork,
	createFranchise,
	createSeason,
	createWork,
	deleteFranchise,
	deleteSeason,
	deleteWork,
	fetchAllFranchises,
	fetchAllWorks,
	fetchFranchise,
	fetchFranchises,
	fetchFranchisesPage,
	fetchMediaCatalogContext,
	fetchWork,
	fetchWorkItemsPage,
	fetchWorks,
	fetchWorksPage,
	type MediaCatalogContext,
	removeEpisode,
	removeFilm,
	removeFranchiseEntry,
	reorderEpisodes,
	reorderFilms,
	reorderFranchiseEntries,
	reorderSeasons,
	updateFranchise,
	updateWork,
	type WorkKind,
} from "@flux/shared";
import {
	useInfiniteQuery,
	useMutation,
	useQuery,
	useQueryClient,
} from "@tanstack/react-query";
import { nextPageParam } from "./infinite";

export type {
	CatalogFranchise,
	CatalogWork,
	MediaCatalogContext,
	WorkKind,
} from "@flux/shared";

function invalidateCatalog(queryClient: ReturnType<typeof useQueryClient>) {
	void queryClient.invalidateQueries({ queryKey: ["works"] });
	void queryClient.invalidateQueries({ queryKey: ["franchises"] });
	void queryClient.invalidateQueries({ queryKey: ["media"] });
}

export function useWorks(kind: WorkKind, tagIDs: number[] = []) {
	return useQuery({
		queryKey: ["works", kind, tagIDs.join(",")],
		queryFn: () => fetchWorks(kind, tagIDs),
	});
}

export function useAllWorks(kind: WorkKind, tagIDs: number[] = []) {
	return useQuery({
		queryKey: ["works", kind, tagIDs.join(","), "all"],
		queryFn: () => fetchAllWorks(kind, tagIDs),
	});
}

export function useWorksInfinite(kind: WorkKind, tagIDs: number[] = []) {
	return useInfiniteQuery({
		queryKey: ["works", kind, tagIDs.join(","), "infinite"],
		queryFn: ({ pageParam }) =>
			fetchWorksPage(kind, tagIDs, undefined, pageParam),
		initialPageParam: 0,
		getNextPageParam: nextPageParam,
	});
}

export function useWorkItemsInfinite(workID: number, enabled = true) {
	return useInfiniteQuery({
		queryKey: ["works", workID, "items", "infinite"],
		queryFn: ({ pageParam }) =>
			fetchWorkItemsPage(workID, undefined, 50, pageParam),
		enabled: enabled && workID > 0,
		initialPageParam: 0,
		getNextPageParam: nextPageParam,
	});
}

export function useWork(id: number, enabled = true) {
	return useQuery({
		queryKey: ["works", id],
		queryFn: () => fetchWork(id),
		enabled: enabled && id > 0,
	});
}

export function useFranchises(tagIDs: number[] = []) {
	return useQuery({
		queryKey: ["franchises", tagIDs.join(",")],
		queryFn: () => fetchFranchises(tagIDs),
	});
}

export function useAllFranchises(tagIDs: number[] = []) {
	return useQuery({
		queryKey: ["franchises", tagIDs.join(","), "all"],
		queryFn: () => fetchAllFranchises(tagIDs),
	});
}

export function useFranchisesInfinite(tagIDs: number[] = []) {
	return useInfiniteQuery({
		queryKey: ["franchises", tagIDs.join(","), "infinite"],
		queryFn: ({ pageParam }) =>
			fetchFranchisesPage(tagIDs, undefined, pageParam),
		initialPageParam: 0,
		getNextPageParam: nextPageParam,
	});
}

export function useFranchise(id: number, enabled = true) {
	return useQuery({
		queryKey: ["franchises", id],
		queryFn: () => fetchFranchise(id),
		enabled: enabled && id > 0,
	});
}

export function useMediaCatalogContext(mediaId: number, enabled = true) {
	return useQuery({
		queryKey: ["media", mediaId, "catalog-context"],
		queryFn: () => fetchMediaCatalogContext(mediaId),
		enabled: enabled && mediaId > 0,
	});
}

export function useCreateWork() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (input: { kind: WorkKind; title: string }) => createWork(input),
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useRemoveMediaFromCatalog() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({
			mediaID,
			context,
		}: {
			mediaID: number;
			context: MediaCatalogContext;
		}) => {
			if (context.season_id !== undefined) {
				return removeEpisode(context.season_id, mediaID);
			}
			if (context.work_id !== undefined) {
				return removeFilm(context.work_id, mediaID);
			}
			return Promise.resolve();
		},
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useUpdateWork() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({
			id,
			...patch
		}: { id: number } & Partial<
			Pick<CatalogWork, "title" | "description" | "cover_url" | "year">
		>) => updateWork(id, patch),
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useDeleteWork() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: deleteWork,
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useCreateSeason() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (input: { workID: number; seasonNumber: number }) =>
			createSeason(input),
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useDeleteSeason() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: deleteSeason,
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useReorderSeasons() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({ workID, ids }: { workID: number; ids: number[] }) =>
			reorderSeasons(workID, ids),
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useAddEpisode() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (input: { seasonID: number; mediaID: number }) =>
			addEpisode(input),
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useRemoveEpisode() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({
			seasonID,
			mediaID,
		}: {
			seasonID: number;
			mediaID: number;
		}) => removeEpisode(seasonID, mediaID),
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useReorderEpisodes() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({ seasonID, ids }: { seasonID: number; ids: number[] }) =>
			reorderEpisodes(seasonID, ids),
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useAddFilm() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({ workID, mediaID }: { workID: number; mediaID: number }) =>
			addFilm(workID, mediaID),
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useRemoveFilm() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({ workID, mediaID }: { workID: number; mediaID: number }) =>
			removeFilm(workID, mediaID),
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useReorderFilms() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({ workID, ids }: { workID: number; ids: number[] }) =>
			reorderFilms(workID, ids),
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useCreateFranchise() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (input: { name: string }) => createFranchise(input),
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useUpdateFranchise() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({
			id,
			...patch
		}: { id: number } & Partial<
			Pick<CatalogFranchise, "name" | "description" | "cover_url">
		>) => updateFranchise(id, patch),
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useDeleteFranchise() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: deleteFranchise,
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useAddFranchiseEntry() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (input: {
			franchiseID: number;
			workID?: number;
			mediaID?: number;
		}) => addFranchiseEntry(input),
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useRemoveFranchiseEntry() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({
			franchiseID,
			entryID,
		}: {
			franchiseID: number;
			entryID: number;
		}) => removeFranchiseEntry(franchiseID, entryID),
		onSuccess: () => invalidateCatalog(queryClient),
	});
}

export function useReorderFranchiseEntries() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({
			franchiseID,
			ids,
		}: {
			franchiseID: number;
			ids: number[];
		}) => reorderFranchiseEntries(franchiseID, ids),
		onSuccess: () => invalidateCatalog(queryClient),
	});
}
