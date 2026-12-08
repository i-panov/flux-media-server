import { Alert, Button, SimpleGrid, Text, Title } from "@mantine/core";
import { useTranslation } from "react-i18next";
import type { Media } from "../../core/media";
import { CardGridSkeletons } from "../media/CardGridSkeletons";
import { TVButton, TVFocusScope } from "../tv/tvFocus";
import { VideoCard } from "./VideoCard";

export type VideoGridProps = {
	items: Media[];
	visibleItems: Media[];
	isPending: boolean;
	isError: boolean;
	isSearching: boolean;
	hasNextPage: boolean;
	isFetchingNextPage: boolean;
	isFetchNextPageError: boolean;
	bulkActive: boolean;
	bulkSelected: number[];
	onToggleSelect: (id: number) => void;
	onRetry: () => void;
	onFetchNextPage: () => void;
};

export function VideoGrid({
	items,
	visibleItems,
	isPending,
	isError,
	isSearching,
	hasNextPage,
	isFetchingNextPage,
	isFetchNextPageError,
	bulkActive,
	bulkSelected,
	onToggleSelect,
	onRetry,
	onFetchNextPage,
}: VideoGridProps) {
	const { t } = useTranslation();
	if (isPending) {
		return <CardGridSkeletons />;
	}
	if (isError && items.length === 0) {
		return (
			<Alert color="red" variant="light" title={t("video.error")}>
				<Button variant="light" size="xs" mt="xs" onClick={onRetry}>
					{t("common.retry")}
				</Button>
			</Alert>
		);
	}
	if (items.length === 0) {
		return <Text c="dimmed">{t("video.empty")}</Text>;
	}
	return (
		<TVFocusScope focusKey="video-page">
			{!isSearching && (
				<Title order={2} size="h4">
					{t("video.all")}
				</Title>
			)}
			<SimpleGrid cols={{ base: 2, sm: 3, md: 4, lg: 5, xl: 6 }} spacing="md">
				{visibleItems.map((media) => (
					<VideoCard
						key={media.id}
						media={media}
						selectable={bulkActive}
						selected={bulkSelected.includes(media.id)}
						onToggleSelect={onToggleSelect}
					/>
				))}
			</SimpleGrid>
			{isFetchNextPageError ? (
				<Alert color="red" variant="light" title={t("video.error")}>
					<Button variant="light" size="xs" mt="xs" onClick={onFetchNextPage}>
						{t("common.retry")}
					</Button>
				</Alert>
			) : (
				hasNextPage && (
					<TVButton
						focusKey="video-load-more"
						variant="light"
						w="fit-content"
						loading={isFetchingNextPage}
						onClick={onFetchNextPage}
					>
						{t("video.loadMore")}
					</TVButton>
				)
			)}
		</TVFocusScope>
	);
}
