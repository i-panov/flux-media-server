import type { Media } from "@flux/shared";
import { router } from "expo-router";
import { Alert, View } from "react-native";
import {
	useFavoriteMedia,
	useFavoriteMediaIds,
	useToggleVideoFavorite,
} from "../api/favorites";
import { useContinueWatching } from "../api/progress";
import { CatalogRows } from "../catalog/CatalogRows";
import { t, useLanguage } from "../i18n";
import { useTheme } from "../theme/ThemeProvider";
import { continueProgressRatio } from "./homeRows";
import { MediaRow, type MediaRowItem } from "./MediaRow";

const EMPTY_IDS: ReadonlySet<number> = new Set<number>();

function openVideo(media: Media): void {
	router.push(`/video/${media.id}`);
}

export function VideoHomeRows({ hidden = false }: { hidden?: boolean }) {
	useLanguage();
	const { spacing } = useTheme();
	const continueQuery = useContinueWatching("video");
	const favorites = useFavoriteMedia("video");
	const favoriteIds = useFavoriteMediaIds("video");
	const toggleFavorite = useToggleVideoFavorite();
	const favoriteSet = favoriteIds.data ?? EMPTY_IDS;

	// Не размонтируем ряды при поиске: компонент остаётся в дереве и
	// просто не рендерит содержимое, чтобы сброс поиска не поднимал
	// заново запросы продолжения/избранного/коллекций.
	if (hidden) {
		return null;
	}

	const onToggleFavorite = (item: MediaRowItem) => {
		toggleFavorite.mutate(
			{
				mediaId: item.media.id,
				favorite: item.isFavorite === true,
				media: item.media,
			},
			{ onError: () => Alert.alert(t("video.favoriteError")) },
		);
	};

	const continueItems: MediaRowItem[] = (continueQuery.data ?? []).map(
		(entry) => ({
			media: entry.media,
			progress: continueProgressRatio(entry, entry.media.duration),
			isFavorite: favoriteSet.has(entry.media.id),
			testID: `continue-card-${entry.media.id}`,
		}),
	);
	const favoriteItems: MediaRowItem[] = favorites.map((media) => ({
		media,
		isFavorite: true,
		testID: `favorite-card-${media.id}`,
	}));

	return (
		<View style={{ gap: spacing.lg, marginBottom: spacing.lg }}>
			<MediaRow
				title={t("continue.watching")}
				items={continueItems}
				testID="continue-row"
				onPressItem={(item) => openVideo(item.media)}
				onFavoriteItem={onToggleFavorite}
			/>
			<MediaRow
				title={t("favorites.title")}
				items={favoriteItems}
				testID="favorite-row"
				onPressItem={(item) => openVideo(item.media)}
				onFavoriteItem={onToggleFavorite}
			/>
			<CatalogRows hidden={hidden} />
		</View>
	);
}
