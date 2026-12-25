import {
	Alert,
	Button,
	Group,
	MultiSelect,
	SimpleGrid,
	Stack,
	Title,
} from "@mantine/core";
import { Clapperboard } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useWorksInfinite, type WorkKind } from "../../api/catalog";
import { useSession } from "../../api/session";
import { useTags } from "../../api/tags";
import { EmptyState } from "../../components/EmptyState";
import { CardGridSkeletons } from "../media/CardGridSkeletons";
import { useTVFocusable } from "../tv/tvFocus";
import { useTVMode } from "../tv/useTVMode";
import { CreateWorkButton } from "./admin/CreateWorkButton";
import { WorkCard } from "./WorkCard";

// eslint-disable-next-line complexity -- встроенный и отдельные режимы вкладок.
export function SeriesPage({
	embedded = false,
	kind,
}: {
	embedded?: boolean;
	kind?: WorkKind;
}) {
	const { t } = useTranslation();
	const [tagIDs, setTagIDs] = useState<string[]>([]);
	const tags = useTags();
	const selectedTags = tagIDs.map(Number);
	const filterTags = (tags.data ?? [])
		.filter((tag) => tag.group === "genre")
		.map((tag) => ({ value: String(tag.id), label: tag.name }));
	const series = useWorksInfinite("series", selectedTags);
	const films = useWorksInfinite("film_series", selectedTags);
	const seriesItems = series.data?.pages.flatMap((page) => page.items) ?? [];
	const filmItems = films.data?.pages.flatMap((page) => page.items) ?? [];
	const session = useSession();
	const { capabilities } = useTVMode();
	const canManage =
		session.data?.is_admin === true && capabilities.canAccessAdmin;
	const { targetRef: tvRef, tvMode } =
		useTVFocusable<HTMLDivElement>("series-page");
	const showSeries = kind !== "film_series";
	const showFilms = kind !== "series";

	const heading =
		kind === "series"
			? t("catalog.series")
			: kind === "film_series"
				? t("catalog.filmSeriesPlural")
				: t("catalog.seriesAndFilms");

	return (
		<Stack
			gap="lg"
			ref={embedded ? undefined : tvRef}
			tabIndex={!embedded && tvMode ? -1 : undefined}
			data-tv-page-root={embedded ? undefined : "true"}
			data-tv-focus-key={embedded ? undefined : "series-page"}
		>
			{kind !== undefined && (
				<Group justify="space-between" wrap="wrap" align="flex-end">
					<Group gap="sm" align="flex-end" wrap="wrap">
						<Title order={2} size="h4">
							{heading}
						</Title>
						<MultiSelect
							placeholder={t("catalog.allGenres")}
							aria-label={t("catalog.tagFilter")}
							data={filterTags}
							value={tagIDs}
							onChange={setTagIDs}
							clearable
							searchable
							nothingFoundMessage={t("video.noTags")}
							w={{ base: "100%", sm: 260 }}
						/>
					</Group>
					{canManage && <CreateWorkButton initialKind={kind} />}
				</Group>
			)}
			{kind === undefined && (
				<Group justify="space-between">
					<Title order={1} size="h2">
						{heading}
					</Title>
					{canManage && <CreateWorkButton />}
				</Group>
			)}
			{!embedded && (
				<MultiSelect
					placeholder={t("catalog.allGenres")}
					aria-label={t("catalog.tagFilter")}
					data={filterTags}
					value={tagIDs}
					onChange={setTagIDs}
					clearable
					searchable
					nothingFoundMessage={t("video.noTags")}
					w={{ base: "100%", sm: 320 }}
				/>
			)}
			{showSeries && series.isError ? (
				<Alert color="red">{t("catalog.error")}</Alert>
			) : showFilms && films.isError ? (
				<Alert color="red">{t("catalog.error")}</Alert>
			) : (
				<>
					{showSeries && (
						<Stack gap="sm">
							{kind === undefined && (
								<Title order={2} size="h4">
									{t("catalog.series")}
								</Title>
							)}
							{series.isPending ? (
								<CardGridSkeletons textLines={1} />
							) : seriesItems.length === 0 ? (
								<EmptyState
									compact
									icon={Clapperboard}
									title={t("catalog.emptySeries")}
									description={t("common.emptyLibraryHint")}
									testID="series-empty"
								/>
							) : (
								<Stack gap="sm">
									<SimpleGrid
										cols={{ base: 2, sm: 3, md: 4, lg: 5 }}
										spacing="md"
									>
										{seriesItems.map((work) => (
											<WorkCard
												key={work.id}
												work={work}
												focusPrefix="series-card"
											/>
										))}
									</SimpleGrid>
									{series.hasNextPage && (
										<Button
											variant="light"
											w="fit-content"
											loading={series.isFetchingNextPage}
											onClick={() => void series.fetchNextPage()}
										>
											{t("catalog.showMore")}
										</Button>
									)}
								</Stack>
							)}
						</Stack>
					)}
					{showFilms && (
						<Stack gap="sm">
							{kind === undefined && (
								<Title order={2} size="h4">
									{t("catalog.filmSeriesPlural")}
								</Title>
							)}
							{films.isPending ? (
								<CardGridSkeletons textLines={1} />
							) : filmItems.length === 0 ? (
								<EmptyState
									compact
									icon={Clapperboard}
									title={t("catalog.emptyFilms")}
									description={t("common.emptyLibraryHint")}
									testID="film-series-empty"
								/>
							) : (
								<Stack gap="sm">
									<SimpleGrid
										cols={{ base: 2, sm: 3, md: 4, lg: 5 }}
										spacing="md"
									>
										{filmItems.map((work) => (
											<WorkCard
												key={work.id}
												work={work}
												focusPrefix="film-series-card"
											/>
										))}
									</SimpleGrid>
									{films.hasNextPage && (
										<Button
											variant="light"
											w="fit-content"
											loading={films.isFetchingNextPage}
											onClick={() => void films.fetchNextPage()}
										>
											{t("catalog.showMore")}
										</Button>
									)}
								</Stack>
							)}
						</Stack>
					)}
				</>
			)}
		</Stack>
	);
}
