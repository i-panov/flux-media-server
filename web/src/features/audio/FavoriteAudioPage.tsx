import {
	Alert,
	Button,
	Group,
	Loader,
	Stack,
	Text,
	Title,
} from "@mantine/core";
import { Link } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useFavoriteMediaQuery } from "../../api/favorites";
import { useAudioPlayer } from "../player/AudioPlayerProvider";
import { AudioTrackRow } from "./AudioTrackRow";

// Отдельный плейлист «Избранное»: только любимые треки. Клик запускает
// очередь из всего избранного с выбранной позиции, а не одиночный трек.
export function FavoriteAudioPage() {
	const { t } = useTranslation();
	const player = useAudioPlayer();
	const query = useFavoriteMediaQuery("audio");
	const items = query.data ?? [];

	return (
		<Stack gap="lg">
			<Group justify="space-between" align="center" wrap="wrap">
				<Title order={1} size="h2">
					{t("favorites.title")}
				</Title>
				<Button
					component={Link}
					to="/audio"
					variant="light"
					leftSection={<ArrowLeft size={16} />}
				>
					{t("audio.back")}
				</Button>
			</Group>
			{query.isPending ? (
				<Loader size="sm" />
			) : query.isError ? (
				<Alert color="red" variant="light" title={t("audio.error")}>
					<Button
						variant="light"
						size="xs"
						mt="xs"
						onClick={() => {
							void query.refetch();
						}}
					>
						{t("common.retry")}
					</Button>
				</Alert>
			) : items.length === 0 ? (
				<Text c="dimmed">{t("favorites.empty")}</Text>
			) : (
				<Stack gap="xs">
					{items.map((media, index) => (
						<AudioTrackRow
							key={media.id}
							media={media}
							onPlay={() => {
								if (player.current?.id === media.id) {
									player.toggle();
									return;
								}
								player.playQueue(items, index);
							}}
							isCurrent={player.current?.id === media.id}
						/>
					))}
				</Stack>
			)}
		</Stack>
	);
}
