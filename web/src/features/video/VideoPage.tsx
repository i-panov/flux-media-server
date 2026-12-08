import {
	Alert,
	Badge,
	Button,
	CloseButton,
	Group,
	MultiSelect,
	SegmentedControl,
	Select,
	SimpleGrid,
	Stack,
	Text,
	TextInput,
	Title,
} from "@mantine/core";
import { useDebouncedValue } from "@mantine/hooks";
import { setFocus } from "@noriginmedia/norigin-spatial-navigation";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { CheckSquare } from "lucide-react";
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
import { CardGridSkeletons } from "../media/CardGridSkeletons";
import { ContinueWatching } from "../media/ContinueWatching";
import { TVButton, TVFocusScope, useTVFocusable } from "../tv/tvFocus";
import { UploadButton } from "../upload/UploadButton";
import { BulkTagBar } from "./BulkTagBar";
import { VideoCard } from "./VideoCard";

type VideoTab = "films" | "videos" | "series" | "film_series" | "franchises";

function VideoTabButton({
	focusKey,
	value,
	onSelect,
	active,
	onDown,
	children,
}: {
	focusKey: string;
	value: VideoTab;
	onSelect: (value: VideoTab) => void;
	active: boolean;
	onDown: () => boolean;
	children: React.ReactNode;
}) {
	const { targetRef, tvMode } = useTVFocusable<HTMLButtonElement>(
		focusKey,
		() => onSelect(value),
		(direction) => {
			if (direction === "down") {
				return onDown();
			}
			const order: VideoTab[] = [
				"videos",
				"films",
				"series",
				"film_series",
				"franchises",
			];
			const index = order.indexOf(value);
			const target =
				direction === "right"
					? order[index + 1]
					: direction === "left"
						? order[index - 1]
						: undefined;
			if (target === undefined) {
				return false;
			}
			void setFocus(`video-tab-${target}`);
			return true;
		},
	);
	return (
		<Button
			ref={targetRef}
			role="tab"
			aria-selected={active}
			variant={active ? "filled" : "default"}
			onClick={() => onSelect(value)}
			onKeyDown={(event) => {
				// В TV-режиме стрелками владеет spatial-навигация (onArrowPress выше),
				// DOM-хендлер — только keyboard-a11y вне TV.
				if (tvMode) return;
				if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
				event.preventDefault();
				const order: VideoTab[] = ["videos", "films", "series", "film_series", "franchises"];
				const index = order.indexOf(value);
				const target = event.key === "ArrowRight" ? order[index + 1] : order[index - 1];
				if (target === undefined) return;
				void setFocus(`video-tab-${target}`);
			}}
		>
			{children}
		</Button>
	);
}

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
			<div className="-mx-1 overflow-x-auto px-1">
				<Group
					role="tablist"
					aria-label={t("catalog.tabs")}
					gap="xs"
					wrap="nowrap"
					w="max-content"
				>
					<VideoTabButton
						focusKey="video-tab-videos"
						value="videos"
						onSelect={setTab}
						active={tab === "videos"}
						onDown={focusFirstCard}
					>
						{t("catalog.videos")}
					</VideoTabButton>
					<VideoTabButton
						focusKey="video-tab-films"
						value="films"
						onSelect={setTab}
						active={tab === "films"}
						onDown={focusFirstCard}
					>
						{t("catalog.films")}
					</VideoTabButton>
					<VideoTabButton
						focusKey="video-tab-series"
						value="series"
						onSelect={setTab}
						active={tab === "series"}
						onDown={focusFirstCard}
					>
						{t("catalog.series")}
					</VideoTabButton>
					<VideoTabButton
						focusKey="video-tab-film-series"
						value="film_series"
						onSelect={setTab}
						active={tab === "film_series"}
						onDown={focusFirstCard}
					>
						{t("catalog.filmSeriesPlural")}
					</VideoTabButton>
					<VideoTabButton
						focusKey="video-tab-franchises"
						value="franchises"
						onSelect={setTab}
						active={tab === "franchises"}
						onDown={focusFirstCard}
					>
						{t("catalog.franchises")}
					</VideoTabButton>
				</Group>
			</div>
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

// eslint-disable-next-line max-lines-per-function -- фильтры, сортировка и массовая разметка.
function MoviesContent({
	format,
	excludeFormat,
}: {
	format?: string;
	excludeFormat?: string;
}) {
	const { t } = useTranslation();
	const [query, setQuery] = useState("");
	const [sort, setSort] = useState<"desc" | "asc">("desc");
	const [selectedFormat, setSelectedFormat] = useState<string | null>(null);
	const [selectedTags, setSelectedTags] = useState<string[]>([]);
	const [bulkActive, setBulkActive] = useState(false);
	const [bulkSelected, setBulkSelected] = useState<number[]>([]);
	const session = useSession();
	const canBulkTag = session.data?.is_admin === true;
	const clearLabel = t("video.clearFilters");
	const tags = useTags();
	const [debounced] = useDebouncedValue(query.trim(), 300);
	const { targetRef: searchRef } = useTVFocusable<HTMLInputElement>(
		"video-search",
		undefined,
		undefined,
		{ secondary: true },
	);
	const { targetRef: sortRef, tvMode } = useTVFocusable<HTMLDivElement>(
		"video-sort",
		() => setSort((prev) => (prev === "asc" ? "desc" : "asc")),
		undefined,
		{ secondary: true },
	);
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

	return (
		<>
			<Group gap="sm" wrap="wrap" align="center">
				<TextInput
					ref={searchRef}
					placeholder={t("video.search")}
					aria-label={t("video.search")}
					value={query}
					onChange={(event) => {
						setQuery(event.currentTarget.value);
					}}
					w={{ base: "100%", sm: 300 }}
				/>
				<Select
					placeholder={t("video.allFormats")}
					aria-label={t("video.formatFilter")}
					data={formatTags}
					value={selectedFormat}
					onChange={setSelectedFormat}
					clearable
					nothingFoundMessage={t("video.noFormatTags")}
					w={{ base: "100%", sm: 170 }}
				/>
				<MultiSelect
					placeholder={t("video.allTags")}
					aria-label={t("video.tagsFilter")}
					data={filterTags}
					value={selectedTags}
					onChange={setSelectedTags}
					clearable
					searchable
					nothingFoundMessage={t("video.noTags")}
					w={{ base: "100%", sm: 220 }}
				/>
				<div ref={sortRef} tabIndex={tvMode ? -1 : undefined}>
					<SegmentedControl
						size="xs"
						value={sort}
						onChange={(value) => setSort(value === "asc" ? "asc" : "desc")}
						data={[
							{ value: "desc", label: t("common.newest") },
							{ value: "asc", label: t("common.oldest") },
						]}
					/>
				</div>
				{canBulkTag && (
					<Button
						variant={bulkActive ? "filled" : "light"}
						size="compact-sm"
						leftSection={<CheckSquare size={16} />}
						onClick={() => {
							setBulkActive((prev) => !prev);
							setBulkSelected([]);
						}}
					>
						{bulkActive ? t("tags.bulkExit") : t("tags.bulkStart")}
					</Button>
				)}
			</Group>
			{(selectedFormat !== null || selectedTags.length > 0) && (
				<Group gap="xs">
					{selectedFormat !== null && (
						<Badge
							variant="light"
							rightSection={
								<CloseButton
									size="xs"
									aria-label={clearLabel}
									onClick={() => setSelectedFormat(null)}
								/>
							}
						>
							{formatTags.find((tag) => tag.value === selectedFormat)?.label}
						</Badge>
					)}
					{selectedTags.map((value) => (
						<Badge
							key={value}
							variant="light"
							rightSection={
								<CloseButton
									size="xs"
									aria-label={clearLabel}
									onClick={() =>
										setSelectedTags((prev) =>
											prev.filter((item) => item !== value),
										)
									}
								/>
							}
						>
							{filterTags.find((tag) => tag.value === value)?.label}
						</Badge>
					))}
					<Button
						variant="subtle"
						size="compact-xs"
						onClick={() => {
							setSelectedFormat(null);
							setSelectedTags([]);
						}}
					>
						{clearLabel}
					</Button>
				</Group>
			)}
			{canBulkTag && bulkActive && (
				<BulkTagBar
					selected={bulkSelected}
					onClear={() => setBulkSelected([])}
				/>
			)}
			{debounced === "" && <ContinueWatching limit={1} />}
			{debounced === "" && <FavoriteSection type="video" />}
			{LEGACY_COLLECTIONS_ENABLED && debounced === "" && (
				<CollectionsSection type="video" />
			)}
			{list.isPending ? (
				<CardGridSkeletons />
			) : list.isError && items.length === 0 ? (
				<Alert color="red" variant="light" title={t("video.error")}>
					<Button
						variant="light"
						size="xs"
						mt="xs"
						onClick={() => {
							void list.refetch();
						}}
					>
						{t("common.retry")}
					</Button>
				</Alert>
			) : items.length === 0 ? (
				<Text c="dimmed">{t("video.empty")}</Text>
			) : (
				<TVFocusScope focusKey="video-page">
					{debounced === "" && (
						<Title order={2} size="h4">
							{t("video.all")}
						</Title>
					)}
					<SimpleGrid
						cols={{ base: 2, sm: 3, md: 4, lg: 5, xl: 6 }}
						spacing="md"
					>
						{visibleItems.map((media) => (
							<VideoCard
								key={media.id}
								media={media}
								selectable={bulkActive}
								selected={bulkSelected.includes(media.id)}
								onToggleSelect={(id) =>
									setBulkSelected((prev) =>
										prev.includes(id)
											? prev.filter((value) => value !== id)
											: [...prev, id],
									)
								}
							/>
						))}
					</SimpleGrid>
					{list.isFetchNextPageError ? (
						<Alert color="red" variant="light" title={t("video.error")}>
							<Button
								variant="light"
								size="xs"
								mt="xs"
								onClick={() => {
									void list.fetchNextPage();
								}}
							>
								{t("common.retry")}
							</Button>
						</Alert>
					) : (
						list.hasNextPage && (
							<TVButton
								focusKey="video-load-more"
								variant="light"
								w="fit-content"
								loading={list.isFetchingNextPage}
								onClick={() => {
									void list.fetchNextPage();
								}}
							>
								{t("video.loadMore")}
							</TVButton>
						)
					)}
				</TVFocusScope>
			)}
		</>
	);
}
