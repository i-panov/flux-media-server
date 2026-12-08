import { Group, Stack, Title } from "@mantine/core";
import { useDebouncedValue } from "@mantine/hooks";
import { setFocus } from "@noriginmedia/norigin-spatial-navigation";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useVideoList } from "../../api/media";
import { useSession } from "../../api/session";
import { useTags } from "../../api/tags";
import { useVisibleMedia } from "../../hooks/useVisibleMedia";
import { FranchisesPage } from "../catalog/FranchisesPage";
import { SeriesPage } from "../catalog/SeriesPage";
import { CollectionsSection } from "../collections/CollectionsSection";
import { LEGACY_COLLECTIONS_ENABLED } from "../collections/legacy";
import { FavoriteSection } from "../favorites/FavoriteSection";
import { ContinueWatching } from "../media/ContinueWatching";
import { useTVFocusable } from "../tv/tvFocus";
import { UploadButton } from "../upload/UploadButton";
import { BulkTagBar } from "./BulkTagBar";
import { VideoGrid } from "./VideoGrid";
import { type VideoTab, VideoTabs } from "./VideoTabs";
import { VideoToolbar } from "./VideoToolbar";

// Legacy-коллекции скрыты из основного UI: каталог сериалов/франшиз
// заменяет их. Прямые маршруты /collections остаются для старых ссылок.
export function VideoPage() {
	const { t } = useTranslation();
	const navigate = useNavigate();
	// eslint-disable-next-line @typescript-eslint/no-unnecessary-type-assertion -- tab живёт в search, но общий SearchSchema его не знает.
	const search = useSearch({ strict: false }) as { tab?: string };
	const tab: VideoTab =
		search.tab === "films"
			? "films"
			: search.tab === "series"
				? "series"
				: search.tab === "film_series"
					? "film_series"
					: search.tab === "franchises"
						? "franchises"
						: "videos";
	const setTab = (value: VideoTab) => {
		void navigate({
			to: "/video",
			search: {
				...search,
				tab: value === "videos" ? undefined : value,
			},
		});
	};

	const { targetRef: tvRef, tvMode } =
		useTVFocusable<HTMLDivElement>("video-page");
	const focusFirstCard = () => {
		const selector =
			tab === "series"
				? '[data-tv-focus-key^="series-card-"]'
				: tab === "film_series"
					? '[data-tv-focus-key^="film-series-card-"]'
					: tab === "franchises"
						? '[data-tv-focus-key^="franchise-card-"]'
						: '[data-tv-focus-key^="video-card-"]';
		const node = document.querySelector<HTMLElement>(selector);
		const key = node?.getAttribute("data-tv-focus-key");
		if (key === null || key === undefined) return false;
		void setFocus(key);
		return true;
	};

	return (
		<Stack
			gap="lg"
			ref={tvRef}
			tabIndex={tvMode ? -1 : undefined}
			data-tv-page-root="true"
			data-tv-focus-key="video-page"
		>
			<Group justify="space-between" align="center" wrap="wrap">
				<Title order={1} size="h2">
					{t("video.title")}
				</Title>
				<UploadButton type="video" />
			</Group>
			<VideoTabs tab={tab} onSelect={setTab} onDown={focusFirstCard} />
			{tab === "films" ? (
				<MoviesContent format="film" />
			) : tab === "videos" ? (
				<MoviesContent excludeFormat="film" />
			) : tab === "series" ? (
				<SeriesPage key="series" embedded kind="series" />
			) : tab === "film_series" ? (
				<SeriesPage key="film_series" embedded kind="film_series" />
			) : (
				<FranchisesPage embedded />
			)}
		</Stack>
	);
}

function MoviesContent({
	format,
	excludeFormat,
}: {
	format?: string;
	excludeFormat?: string;
}) {
	const [query, setQuery] = useState("");
	const [sort, setSort] = useState<"desc" | "asc">("desc");
	const [selectedFormat, setSelectedFormat] = useState<string | null>(null);
	const [selectedTags, setSelectedTags] = useState<string[]>([]);
	const [bulkActive, setBulkActive] = useState(false);
	const [bulkSelected, setBulkSelected] = useState<number[]>([]);
	const session = useSession();
	const canBulkTag = session.data?.is_admin === true;
	const tags = useTags();
	const [debounced] = useDebouncedValue(query.trim(), 300);
	const filterTags = (tags.data ?? [])
		.filter((tag) => tag.group === "genre")
		.map((tag) => ({ value: String(tag.id), label: tag.name }));
	const formatTags = (tags.data ?? [])
		.filter((tag) => tag.group === "format")
		.map((tag) => ({ value: String(tag.id), label: tag.name }));
	// Формат и жанры передаются раздельно: сервер применяет их как AND,
	// иначе «фильм + боевик» вернул бы все фильмы и все боевики.
	const selectedTagIDs = selectedTags.map(Number);
	const list = useVideoList(
		debounced,
		sort,
		format,
		excludeFormat,
		selectedFormat === null ? undefined : Number(selectedFormat),
		selectedTagIDs,
	);
	const items = list.data?.pages.flatMap((page) => page.items) ?? [];
	const visibleItems = useVisibleMedia("video", items, debounced !== "");
	const isSearching = debounced !== "";

	return (
		<>
			<VideoToolbar
				query={query}
				onQueryChange={setQuery}
				sort={sort}
				onSortChange={setSort}
				onToggleSort={() => {
					setSort((prev) => (prev === "asc" ? "desc" : "asc"));
				}}
				selectedFormat={selectedFormat}
				onSelectedFormatChange={setSelectedFormat}
				selectedTags={selectedTags}
				onSelectedTagsChange={setSelectedTags}
				onRemoveTag={(value: string) => {
					setSelectedTags((prev) => prev.filter((item) => item !== value));
				}}
				formatTags={formatTags}
				filterTags={filterTags}
				canBulkTag={canBulkTag}
				bulkActive={bulkActive}
				onToggleBulk={() => {
					setBulkActive((prev) => !prev);
					setBulkSelected([]);
				}}
			/>
			{canBulkTag && bulkActive && (
				<BulkTagBar
					selected={bulkSelected}
					onClear={() => setBulkSelected([])}
				/>
			)}
			{!isSearching && <ContinueWatching limit={1} />}
			{!isSearching && <FavoriteSection type="video" />}
			{LEGACY_COLLECTIONS_ENABLED && !isSearching && (
				<CollectionsSection type="video" />
			)}
			<VideoGrid
				items={items}
				visibleItems={visibleItems}
				isPending={list.isPending}
				isError={list.isError}
				isSearching={isSearching}
				hasNextPage={list.hasNextPage}
				isFetchingNextPage={list.isFetchingNextPage}
				isFetchNextPageError={list.isFetchNextPageError}
				bulkActive={bulkActive}
				bulkSelected={bulkSelected}
				onToggleSelect={(id) =>
					setBulkSelected((prev) =>
						prev.includes(id)
							? prev.filter((value) => value !== id)
							: [...prev, id],
					)
				}
				onRetry={() => {
					void list.refetch();
				}}
				onFetchNextPage={() => {
					void list.fetchNextPage();
				}}
			/>
		</>
	);
}
