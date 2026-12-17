import {
	queryOptions,
	useMutation,
	useQuery,
	useQueryClient,
} from "@tanstack/react-query";
import type { Media, MediaType } from "../core/media";
import {
	fetchFavoriteArtistIds,
	fetchFavoriteMedia,
	toggleArtistFavorite,
	toggleFavorite,
} from "./client";

function favoritesAllQueryOptions(type: MediaType, enabled = true) {
	return queryOptions({
		queryKey: ["favorites", type, "all"],
		queryFn: () => fetchFavoriteMedia(type),
		retry: false,
		refetchOnWindowFocus: false,
		enabled,
	});
}

export function useFavoriteMedia(type: MediaType, enabled = true): Media[] {
	return useQuery(favoritesAllQueryOptions(type, enabled)).data ?? [];
}

export function useFavoriteMediaQuery(type: MediaType, enabled = true) {
	return useQuery(favoritesAllQueryOptions(type, enabled));
}

export function useFavoriteIds(type: MediaType, enabled = true) {
	return useQuery({
		...favoritesAllQueryOptions(type, enabled),
		select: (media: Media[]) => new Set(media.map((item) => item.id)),
	});
}

export function useToggleFavorite(type: MediaType) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({
			mediaId,
			favorite,
		}: {
			mediaId: number;
			favorite: boolean;
		}) => toggleFavorite(mediaId, favorite),
		onSuccess: () => {
			void queryClient.invalidateQueries({ queryKey: ["favorites", type] });
		},
	});
}

const artistFavoritesKey = ["favorites", "artists", "all"] as const;

function artistFavoritesQueryOptions(enabled = true) {
	return queryOptions({
		queryKey: artistFavoritesKey,
		queryFn: () => fetchFavoriteArtistIds(),
		retry: false,
		refetchOnWindowFocus: false,
		enabled,
	});
}

export function useFavoriteArtistIds(enabled = true) {
	return useQuery(artistFavoritesQueryOptions(enabled));
}

export function useToggleArtistFavorite() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({
			artistId,
			favorite,
		}: {
			artistId: number;
			favorite: boolean;
		}) => toggleArtistFavorite(artistId, favorite),
		onSuccess: () => {
			void queryClient.invalidateQueries({ queryKey: artistFavoritesKey });
		},
	});
}
