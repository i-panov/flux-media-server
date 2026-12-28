import {
	Alert,
	Button,
	Card,
	Skeleton,
	Stack,
	Text,
	Title,
} from "@mantine/core";
import { Link } from "@tanstack/react-router";
import { Clapperboard } from "lucide-react";
import { useTranslation } from "react-i18next";
import {
	type CatalogSeason,
	useWork,
	useWorkItemsInfinite,
} from "../../api/catalog";
import { EmptyState } from "../../components/EmptyState";
import { formatDuration } from "../../core/format";
import { clickFirstLink, useTVFocusable } from "../tv/tvFocus";
import { WorkAdminPanel } from "./admin/WorkAdminPanel";

function EpisodeLink({
	mediaId,
	title,
	subtitle,
	focusKey,
}: {
	mediaId: number;
	title: string;
	subtitle?: string;
	focusKey: string;
}) {
	const { targetRef, tvMode } = useTVFocusable<HTMLDivElement>(
		focusKey,
		clickFirstLink,
	);
	return (
		<div ref={targetRef} tabIndex={tvMode ? -1 : undefined}>
			<Link
				to="/video/$id"
				params={{ id: String(mediaId) }}
				className="no-underline [color:inherit]"
			>
				<Card withBorder padding="sm" radius="md">
					<Text fw={500}>{title}</Text>
					{subtitle && (
						<Text size="xs" c="dimmed">
							{subtitle}
						</Text>
					)}
				</Card>
			</Link>
		</div>
	);
}

export function SeriesDetailPage({ id }: { id: number }) {
	const { t } = useTranslation();
	const work = useWork(id);
	const hasInlineData =
		work.data !== undefined &&
		((work.data.items ?? []).length > 0 ||
			(work.data.seasons ?? []).some(
				(season) => (season.items ?? []).length > 0,
			));
	const paged = useWorkItemsInfinite(
		id,
		work.data !== undefined && !hasInlineData,
	);
	const { targetRef: tvRef, tvMode } = useTVFocusable<HTMLDivElement>(
		`series-detail-page-${id}`,
	);
	const { targetRef: loadingRef, tvMode: loadingTVMode } =
		useTVFocusable<HTMLDivElement>(`series-detail-loading-${id}`);

	if (work.isPending) {
		return (
			<Stack
				ref={loadingRef}
				tabIndex={loadingTVMode ? -1 : undefined}
				gap="md"
				data-tv-page-root="true"
				data-tv-focus-key={`series-detail-loading-${id}`}
			>
				<Skeleton height={30} width="42%" radius="sm" />
				<Skeleton height={18} width="70%" radius="sm" />
				<Skeleton height={96} radius="md" />
			</Stack>
		);
	}
	if (work.isError || !work.data) {
		return (
			<Alert color="red" variant="light" title={t("catalog.error")}>
				<Button
					variant="light"
					size="xs"
					mt="xs"
					onClick={() => void work.refetch()}
				>
					{t("common.retry")}
				</Button>
			</Alert>
		);
	}

	const data = work.data;
	const pagedItems = paged.data?.pages.flatMap((page) => page.items) ?? [];
	const filmItems = hasInlineData ? (data.items ?? []) : pagedItems;
	const seasonItems = (season: CatalogSeason) =>
		hasInlineData
			? (season.items ?? [])
			: pagedItems.filter((item) => item.season_id === season.id);
	const titleOf = (title: string | undefined, fallbackID: number) =>
		title?.trim() || `#${fallbackID}`;
	return (
		<Stack
			gap="lg"
			ref={tvRef}
			tabIndex={tvMode ? -1 : undefined}
			data-tv-page-root="true"
			data-tv-focus-key={`series-detail-page-${id}`}
		>
			<Title order={1} size="h2">
				{data.title}
			</Title>
			{data.description && <Text c="dimmed">{data.description}</Text>}
			{data.kind === "film_series" ? (
				filmItems.length === 0 && !paged.hasNextPage ? (
					<EmptyState
						compact
						icon={Clapperboard}
						title={t("catalog.noFilms")}
						description={t("common.emptyLibraryHint")}
						testID="series-empty"
					/>
				) : (
					<Stack gap="xs">
						{filmItems.map((item) => (
							<EpisodeLink
								key={item.id}
								mediaId={item.media_id}
								title={titleOf(item.media?.title, item.media_id)}
								focusKey={`film-item-${item.id}`}
							/>
						))}
					</Stack>
				)
			) : (data.seasons ?? []).length === 0 ? (
				<EmptyState
					compact
					icon={Clapperboard}
					title={t("catalog.noSeasons")}
					description={t("common.emptyLibraryHint")}
					testID="series-seasons-empty"
				/>
			) : (
				data.seasons?.map((season) => (
					<Stack key={season.id} gap="sm">
						<Title order={2} size="h4">
							{season.title ||
								t("catalog.season", { number: season.season_number })}
						</Title>
						{seasonItems(season).length === 0 && !paged.hasNextPage ? (
							<EmptyState
								compact
								icon={Clapperboard}
								title={t("catalog.noEpisodes")}
							/>
						) : (
							<Stack gap="xs">
								{seasonItems(season).map((item) => (
									<EpisodeLink
										key={item.id}
										mediaId={item.media_id}
										title={`${item.episode_number == null ? "" : `${item.episode_number}. `}${titleOf(item.media?.title, item.media_id)}`}
										subtitle={
											item.media && item.media.duration > 0
												? formatDuration(item.media.duration)
												: undefined
										}
										focusKey={`episode-${item.id}`}
									/>
								))}
							</Stack>
						)}
					</Stack>
				))
			)}
			{paged.hasNextPage && (
				<Button
					variant="light"
					loading={paged.isFetchingNextPage}
					onClick={() => void paged.fetchNextPage()}
				>
					{t("video.loadMore")}
				</Button>
			)}
			<WorkAdminPanel work={data} />
		</Stack>
	);
}
