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
import { ArrowLeft, Heart } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useFavoriteMediaQuery } from "../../api/favorites";
import { EmptyState } from "../../components/EmptyState";
import { useAudioPlayer } from "../player/AudioPlayerProvider";
import { clickNode, TVFocusScope, useTVFocusable } from "../tv/tvFocus";
import { AudioTrackRow } from "./AudioTrackRow";

// Отдельный плейлист «Избранное»: только любимые треки. Клик запускает
// очередь из всего избранного с выбранной позиции, а не одиночный трек.
export function FavoriteAudioPage() {
	const { t } = useTranslation();
	const player = useAudioPlayer();
	const query = useFavoriteMediaQuery("audio");
	const items = query.data ?? [];
	const { targetRef: tvRef, tvMode } = useTVFocusable<HTMLDivElement>(
		"audio-favorites-page",
	);
	const { targetRef: tvBackRef } = useTVFocusable<HTMLAnchorElement>(
		"audio-favorites-back",
		clickNode,
		undefined,
		{ secondary: true },
	);

	return (
		<Stack
			ref={tvRef}
			tabIndex={tvMode ? -1 : undefined}
			data-tv-page-root="true"
			data-tv-focus-key="audio-favorites-page"
			gap="lg"
		>
			<TVFocusScope focusKey="audio-favorites-page">
				<Group justify="space-between" align="center" wrap="wrap">
					<Title order={1} size="h2">
						{t("favorites.title")}
					</Title>
					<Button
						component={Link}
						to="/audio"
						ref={tvBackRef}
						variant="light"
						leftSection={<ArrowLeft size={16} />}
					>
						{t("audio.back")}
					</Button>
				</Group>
				{query.isError && items.length > 0 && (
					<Alert color="yellow" variant="light">
						<Group gap="xs">
							<Text size="sm">{t("audio.error")}</Text>
							<Button
								variant="light"
								size="xs"
								onClick={() => {
									void query.refetch();
								}}
							>
								{t("common.retry")}
							</Button>
						</Group>
					</Alert>
				)}
				{query.isPending && items.length === 0 ? (
					<Loader size="sm" />
				) : query.isError && items.length === 0 ? (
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
					<EmptyState
						icon={Heart}
						title={t("favorites.empty")}
						description={t("common.emptyLibraryHint")}
						testID="favorites-empty"
					/>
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
			</TVFocusScope>
		</Stack>
	);
}
