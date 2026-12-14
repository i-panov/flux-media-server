import {
	cancelTranscode,
	deleteOriginal,
	deleteUser,
	getMaintenance,
	getStorage,
	listOriginalsPage,
	listTranscodesPage,
	listUsers,
	retryTranscode,
	setAutoCleanup,
	setUserAdmin,
	startMaintenance,
} from "@flux/shared";
import {
	useInfiniteQuery,
	useMutation,
	useQuery,
	useQueryClient,
} from "@tanstack/react-query";
import { nextPageParam } from "./infinite";

export function useAdminUsers() {
	return useQuery({
		queryKey: ["admin", "users"],
		queryFn: () => listUsers(),
	});
}

export function useSetUserAdmin() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({ id, isAdmin }: { id: number; isAdmin: boolean }) =>
			setUserAdmin(id, isAdmin),
		onSuccess: () => {
			void queryClient.invalidateQueries({ queryKey: ["admin", "users"] });
		},
	});
}

export function useDeleteUser() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: deleteUser,
		onSuccess: () => {
			void queryClient.invalidateQueries({ queryKey: ["admin", "users"] });
		},
	});
}

export function useStorage() {
	return useQuery({
		queryKey: ["admin", "storage"],
		queryFn: () => getStorage(),
	});
}

export function useSetAutoCleanup() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: setAutoCleanup,
		onSuccess: () => {
			void queryClient.invalidateQueries({ queryKey: ["admin", "storage"] });
		},
	});
}

export function useTranscodesInfinite() {
	return useInfiniteQuery({
		queryKey: ["admin", "transcodes", "infinite"],
		queryFn: ({ pageParam }) => listTranscodesPage(undefined, pageParam),
		initialPageParam: 0,
		getNextPageParam: nextPageParam,
		refetchInterval: (query) =>
			(query.state.data?.pages.flatMap((page) => page.items) ?? []).some(
				(row) => row.status === "processing" || row.status === "queued",
			)
				? 3000
				: false,
	});
}

export function useCancelTranscode() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: cancelTranscode,
		onSuccess: () => {
			void queryClient.invalidateQueries({ queryKey: ["admin", "transcodes"] });
		},
	});
}

export function useRetryTranscode() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: retryTranscode,
		onSuccess: () => {
			void queryClient.invalidateQueries({ queryKey: ["admin", "transcodes"] });
		},
	});
}

export function useOriginalsInfinite() {
	return useInfiniteQuery({
		queryKey: ["admin", "originals", "infinite"],
		queryFn: ({ pageParam }) => listOriginalsPage(undefined, pageParam),
		initialPageParam: 0,
		getNextPageParam: nextPageParam,
	});
}

export function useDeleteOriginal() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: deleteOriginal,
		onSuccess: () => {
			void queryClient.invalidateQueries({ queryKey: ["admin", "originals"] });
			void queryClient.invalidateQueries({ queryKey: ["admin", "storage"] });
		},
	});
}

export function useMaintenance() {
	return useQuery({
		queryKey: ["admin", "maintenance"],
		queryFn: getMaintenance,
		refetchInterval: (query) =>
			query.state.data?.state.running === true ? 2000 : false,
	});
}

export function useBackfill(kind: "thumbnails" | "covers") {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: () => startMaintenance(kind),
		onSuccess: () => {
			void queryClient.invalidateQueries({
				queryKey: ["admin", "maintenance"],
			});
		},
	});
}
