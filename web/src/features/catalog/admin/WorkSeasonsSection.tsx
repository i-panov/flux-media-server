import { Button, Card, Group, Stack, Text, Title } from "@mantine/core";
import { Link } from "@tanstack/react-router";
import { Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import type { CatalogSeason, CatalogWork } from "../../../api/catalog";
import { SortableList } from "./SortableList";

export type WorkSeasonsSectionProps = {
	work: CatalogWork;
	reorderSeasonsPending: boolean;
	reorderEpisodesPending: boolean;
	onReorderSeasons: (ids: number[]) => void;
	onDeleteSeason: (season: CatalogSeason) => void;
	onAddEpisode: (season: CatalogSeason) => void;
	onRemoveEpisode: (seasonID: number, mediaID: number) => void;
	onReorderEpisodes: (seasonID: number, ids: number[]) => void;
	onAddSeason: () => void;
};

export function WorkSeasonsSection({
	work,
	reorderSeasonsPending,
	reorderEpisodesPending,
	onReorderSeasons,
	onDeleteSeason,
	onAddEpisode,
	onRemoveEpisode,
	onReorderEpisodes,
	onAddSeason,
}: WorkSeasonsSectionProps) {
	const { t } = useTranslation();
	return (
		<Stack gap="sm">
			<Group justify="space-between">
				<Title order={3} size="h5">
					{t("catalog.admin.seasons")}
				</Title>
				<Button size="xs" onClick={onAddSeason}>
					{t("catalog.admin.addSeason")}
				</Button>
			</Group>
			{(work.seasons ?? []).length === 0 ? (
				<Text size="sm" c="dimmed">
					{t("catalog.admin.noSeasons")}
				</Text>
			) : (
				<SortableList
					disabled={reorderSeasonsPending}
					ids={(work.seasons ?? []).map((season) => season.id)}
					onReorder={onReorderSeasons}
				>
					{(id) => {
						const season = work.seasons?.find((row) => row.id === id);
						if (!season) return null;
						return (
							<Card withBorder padding="xs" radius="md">
								<Group justify="space-between" wrap="nowrap">
									<Text fw={500}>
										{season.title ||
											t("catalog.season", { number: season.season_number })}
									</Text>
									<Group gap="xs">
										<Button
											size="compact-xs"
											variant="light"
											onClick={() => onAddEpisode(season)}
										>
											{t("catalog.admin.episode")}
										</Button>
										<Button
											size="compact-xs"
											color="red"
											variant="subtle"
											aria-label={`${t("catalog.admin.delete")}: ${season.title || t("catalog.season", { number: season.season_number })}`}
											disabled={(work.seasons ?? []).length <= 1}
											leftSection={<Trash2 size={14} />}
											onClick={() => onDeleteSeason(season)}
										/>
									</Group>
								</Group>
								{(season.items ?? []).length > 0 && (
									<Stack gap={4} mt="xs">
										<SortableList
											disabled={reorderEpisodesPending}
											ids={(season.items ?? []).map((item) => item.id)}
											onReorder={(ids) => onReorderEpisodes(season.id, ids)}
										>
											{(itemID) => {
												const item = season.items?.find(
													(row) => row.id === itemID,
												);
												if (!item) return null;
												return (
													<Group justify="space-between" wrap="nowrap">
														<Link
															to="/video/$id"
															params={{ id: String(item.media_id) }}
															className="no-underline [color:inherit]"
														>
															<Text size="sm" lineClamp={1}>
																{item.episode_number == null
																	? ""
																	: `${item.episode_number}. `}
																{item.media?.title ?? `#${item.media_id}`}
															</Text>
														</Link>
														<Button
															size="compact-xs"
															color="red"
															variant="subtle"
															onClick={() =>
																onRemoveEpisode(season.id, item.media_id)
															}
														>
															{t("catalog.admin.remove")}
														</Button>
													</Group>
												);
											}}
										</SortableList>
									</Stack>
								)}
							</Card>
						);
					}}
				</SortableList>
			)}
		</Stack>
	);
}
