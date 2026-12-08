import { Stack } from "@mantine/core";
import { useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
	type CatalogSeason,
	type CatalogWork,
	useAddEpisode,
	useAddFilm,
	useCreateSeason,
	useDeleteSeason,
	useDeleteWork,
	useRemoveEpisode,
	useRemoveFilm,
	useReorderEpisodes,
	useReorderFilms,
	useReorderSeasons,
	useUpdateWork,
} from "../../../api/catalog";
import { useSession } from "../../../api/session";
import { useTVMode } from "../../tv/useTVMode";
import { WorkAdminHeader } from "./WorkAdminHeader";
import { WorkEditModal } from "./WorkEditModal";
import { WorkEpisodeModal } from "./WorkEpisodeModal";
import { WorkFilmModal } from "./WorkFilmModal";
import { WorkFilmsSection } from "./WorkFilmsSection";
import { WorkSeasonModal } from "./WorkSeasonModal";
import { WorkSeasonsSection } from "./WorkSeasonsSection";

export function WorkAdminPanel({ work }: { work: CatalogWork }) {
	const { t } = useTranslation();
	const session = useSession();
	const { capabilities } = useTVMode();
	const navigate = useNavigate();
	const isAdmin = session.data?.is_admin === true;
	const update = useUpdateWork();
	const removeWork = useDeleteWork();
	const createSeason = useCreateSeason();
	const deleteSeason = useDeleteSeason();
	const reorderSeasons = useReorderSeasons();
	const addEpisode = useAddEpisode();
	const removeEpisode = useRemoveEpisode();
	const reorderEpisodes = useReorderEpisodes();
	const addFilm = useAddFilm();
	const removeFilm = useRemoveFilm();
	const reorderFilms = useReorderFilms();
	const [error, setError] = useState<string | null>(null);
	const [editOpen, setEditOpen] = useState(false);
	const [title, setTitle] = useState(work.title);
	const [description, setDescription] = useState(work.description);
	const [coverURL, setCoverURL] = useState(work.cover_url);
	const [year, setYear] = useState<number | string>(work.year);
	const [seasonOpen, setSeasonOpen] = useState(false);
	const [seasonNumber, setSeasonNumber] = useState<number | string>(1);
	const [seasonTitle, setSeasonTitle] = useState("");
	const [episodeSeason, setEpisodeSeason] = useState<CatalogSeason | null>(
		null,
	);
	const [episodeMedia, setEpisodeMedia] = useState<string | null>(null);
	const [episodeNumber, setEpisodeNumber] = useState<number | string>("");
	const [filmOpen, setFilmOpen] = useState(false);
	const [filmMedia, setFilmMedia] = useState<string | null>(null);

	if (!isAdmin || !capabilities.canAccessAdmin) return null;

	const openSeason = () => {
		const next =
			Math.max(
				0,
				...(work.seasons ?? []).map((season) => season.season_number),
			) + 1;
		setSeasonNumber(next);
		setSeasonTitle("");
		setSeasonOpen(true);
	};

	const run = async (action: () => Promise<unknown>) => {
		setError(null);
		try {
			await action();
		} catch (err) {
			setError(err instanceof Error ? err.message : t("catalog.admin.error"));
		}
	};

	return (
		<Stack gap="md">
			<WorkAdminHeader
				work={work}
				error={error}
				onEdit={() => setEditOpen(true)}
				onDelete={() => {
					if (window.confirm(t("catalog.admin.deleteWorkConfirm"))) {
						void run(async () => {
							await removeWork.mutateAsync(work.id);
							await navigate({ to: "/video", replace: true });
						});
					}
				}}
			/>

			{work.kind === "series" ? (
				<WorkSeasonsSection
					work={work}
					reorderSeasonsPending={reorderSeasons.isPending}
					reorderEpisodesPending={reorderEpisodes.isPending}
					onReorderSeasons={(ids) =>
						void run(() => reorderSeasons.mutateAsync({ workID: work.id, ids }))
					}
					onDeleteSeason={(season) => {
						if (window.confirm(t("catalog.admin.deleteSeasonConfirm"))) {
							void run(() => deleteSeason.mutateAsync(season.id));
						}
					}}
					onAddEpisode={(season) => setEpisodeSeason(season)}
					onRemoveEpisode={(seasonID, mediaID) =>
						void run(() => removeEpisode.mutateAsync({ seasonID, mediaID }))
					}
					onReorderEpisodes={(seasonID, ids) =>
						void run(() => reorderEpisodes.mutateAsync({ seasonID, ids }))
					}
					onAddSeason={openSeason}
				/>
			) : (
				<WorkFilmsSection
					work={work}
					reorderFilmsPending={reorderFilms.isPending}
					onReorderFilms={(ids) =>
						void run(() => reorderFilms.mutateAsync({ workID: work.id, ids }))
					}
					onRemoveFilm={(mediaID) =>
						void run(() => removeFilm.mutateAsync({ workID: work.id, mediaID }))
					}
					onAddFilm={() => setFilmOpen(true)}
				/>
			)}

			<WorkEditModal
				opened={editOpen}
				error={error}
				title={title}
				description={description}
				coverURL={coverURL}
				year={year}
				onClose={() => setEditOpen(false)}
				onTitleChange={setTitle}
				onDescriptionChange={setDescription}
				onCoverURLChange={setCoverURL}
				onYearChange={setYear}
				onSave={() =>
					void run(async () => {
						await update.mutateAsync({
							id: work.id,
							title: title.trim(),
							description,
							cover_url: coverURL,
							year: typeof year === "number" ? year : undefined,
						});
						setEditOpen(false);
					})
				}
			/>

			<WorkSeasonModal
				opened={seasonOpen}
				error={error}
				seasonNumber={seasonNumber}
				seasonTitle={seasonTitle}
				createPending={createSeason.isPending}
				onClose={() => setSeasonOpen(false)}
				onSeasonNumberChange={setSeasonNumber}
				onSeasonTitleChange={setSeasonTitle}
				onCreate={() =>
					void run(async () => {
						if (typeof seasonNumber !== "number") return;
						await createSeason.mutateAsync({
							workID: work.id,
							seasonNumber,
							title: seasonTitle.trim(),
						});
						setSeasonOpen(false);
					})
				}
			/>

			<WorkEpisodeModal
				opened={episodeSeason !== null}
				error={error}
				episodeMedia={episodeMedia}
				episodeNumber={episodeNumber}
				onClose={() => {
					setEpisodeSeason(null);
					setEpisodeMedia(null);
					setEpisodeNumber("");
				}}
				onEpisodeMediaChange={setEpisodeMedia}
				onEpisodeNumberChange={setEpisodeNumber}
				onAdd={() =>
					void run(async () => {
						if (episodeSeason === null || episodeMedia === null) return;
						await addEpisode.mutateAsync({
							seasonID: episodeSeason.id,
							mediaID: Number(episodeMedia),
							episodeNumber:
								typeof episodeNumber === "number" ? episodeNumber : undefined,
						});
						setEpisodeSeason(null);
						setEpisodeMedia(null);
						setEpisodeNumber("");
					})
				}
			/>

			<WorkFilmModal
				opened={filmOpen}
				error={error}
				filmMedia={filmMedia}
				onClose={() => {
					setFilmOpen(false);
					setFilmMedia(null);
				}}
				onFilmMediaChange={setFilmMedia}
				onAdd={() =>
					void run(async () => {
						if (filmMedia === null) return;
						await addFilm.mutateAsync({
							workID: work.id,
							mediaID: Number(filmMedia),
						});
						setFilmOpen(false);
						setFilmMedia(null);
					})
				}
			/>
		</Stack>
	);
}
