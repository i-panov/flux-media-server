import { Button, Group, Stack, Text, Title } from "@mantine/core";
import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import type { CatalogItem, CatalogWork } from "../../../api/catalog";
import { SortableList } from "./SortableList";

export type WorkFilmsSectionProps = {
	work: CatalogWork;
	reorderFilmsPending: boolean;
	onReorderFilms: (ids: number[]) => void;
	onRemoveFilm: (mediaID: number) => void;
	onAddFilm: () => void;
};

export function WorkFilmsSection({
	work,
	reorderFilmsPending,
	onReorderFilms,
	onRemoveFilm,
	onAddFilm,
}: WorkFilmsSectionProps) {
	const { t } = useTranslation();
	return (
		<Stack gap="sm">
			<Group justify="space-between">
				<Title order={3} size="h5">
					{t("catalog.admin.films")}
				</Title>
				<Button size="xs" onClick={onAddFilm}>
					{t("catalog.admin.addFilm")}
				</Button>
			</Group>
			<SortableList
				disabled={reorderFilmsPending}
				ids={(work.items ?? []).map((item) => item.id)}
				onReorder={onReorderFilms}
			>
				{(id) => {
					const item = work.items?.find((row: CatalogItem) => row.id === id);
					if (!item) return null;
					return (
						<Group justify="space-between" wrap="nowrap">
							<Link
								to="/video/$id"
								params={{ id: String(item.media_id) }}
								className="no-underline [color:inherit]"
							>
								<Text size="sm">
									{item.media?.title ?? `#${item.media_id}`}
								</Text>
							</Link>
							<Button
								size="compact-xs"
								color="red"
								variant="subtle"
								onClick={() => onRemoveFilm(item.media_id)}
							>
								{t("catalog.admin.remove")}
							</Button>
						</Group>
					);
				}}
			</SortableList>
		</Stack>
	);
}
