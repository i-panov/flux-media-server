import Ionicons from "@expo/vector-icons/Ionicons";
import { type Media, normalizeSearchQuery, type SortOrder } from "@flux/shared";
import { router } from "expo-router";
import { useCallback, useMemo, useState } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { useAudioList } from "../../src/api/media";
import { MediaActionsSheet } from "../../src/components/MediaActionsSheet";
import { MediaList } from "../../src/components/MediaList";
import { MediaSearchBar } from "../../src/components/MediaSearchBar";
import { Screen } from "../../src/components/Screen";
import { SectionHeader } from "../../src/components/SectionHeader";
import { UploadAction } from "../../src/components/UploadAction";
import { t, useLanguage } from "../../src/i18n";
import { useDebouncedValue } from "../../src/media/useDebouncedValue";
import { useAudioActions } from "../../src/player/AudioProvider";
import { useTheme } from "../../src/theme/ThemeProvider";
import { isTV } from "../../src/tv/profile";
import { TVVideoList } from "../../src/tv/TVVideoList";

function FavoritePlaylistShortcut() {
	const { colors, radii, spacing } = useTheme();
	return (
		<Pressable
			accessibilityRole="button"
			accessibilityLabel={t("favorites.title")}
			onPress={() => router.push("/audio/favorites")}
			testID="audio-open-favorites"
			style={({ pressed }) => [
				styles.playlist,
				{
					borderColor: colors.border,
					backgroundColor: colors.surface,
					borderRadius: radii.md,
					padding: spacing.md,
				},
				pressed && styles.pressed,
			]}
		>
			<View style={[styles.playlistLeft, { gap: spacing.sm }]}>
				<Ionicons name="heart" size={20} color={colors.accent} />
				<Text style={[styles.playlistTitle, { color: colors.text }]}>
					{t("favorites.title")}
				</Text>
			</View>
			<Ionicons name="chevron-forward" size={18} color={colors.textMuted} />
		</Pressable>
	);
}

export default function AudioScreen() {
	useLanguage();
	const [query, setQuery] = useState("");
	const [sort, setSort] = useState<SortOrder>("desc");
	const [actionsMedia, setActionsMedia] = useState<Media | null>(null);
	const debouncedQuery = useDebouncedValue(query);
	// Raw-значение нужно только для мгновенного выбора пустого состояния;
	// сам запрос уходит после debounce.
	const searching = debouncedQuery !== "" || normalizeSearchQuery(query) !== "";
	const list = useAudioList(debouncedQuery, sort);
	// Только stable actions-контекст: вкладка не перерисовывается каждые
	// 500 мс от currentTime мини-плеера.
	const { playQueue } = useAudioActions();
	// Основной каталог показывает все треки, включая избранные. Очередь
	// стартует из уже загруженных страниц в видимом порядке.
	const items = useMemo(
		() => list.data?.pages.flatMap((page) => page.items) ?? [],
		[list.data],
	);

	const onPressItem = useCallback(
		(item: Media) => {
			const startIndex = items.findIndex(
				(candidate) => candidate.id === item.id,
			);
			playQueue(items, Math.max(startIndex, 0));
		},
		[items, playQueue],
	);

	return (
		<Screen>
			<SectionHeader
				title={t("audio.title")}
				titleStyle={{ fontSize: 24 }}
				actionLabel={t("artists.title")}
				onActionPress={() => router.push("/artists")}
				actionTestID="audio-open-artists"
				trailing={<UploadAction type="audio" />}
			/>
			<FavoritePlaylistShortcut />
			<MediaSearchBar
				value={query}
				onChangeText={setQuery}
				sort={sort}
				onSortChange={setSort}
				placeholder={t("audio.search")}
				testID="audio-search"
			/>
			{isTV ? (
				<TVVideoList
					items={items}
					onPressItem={onPressItem}
					onEndReached={() => {
						if (list.hasNextPage && !list.isFetchingNextPage) {
							void list.fetchNextPage();
						}
					}}
					isPending={list.isPending}
					isError={list.isError && items.length === 0}
					isFetchingNextPage={list.isFetchingNextPage}
					onRetry={() => void list.refetch()}
				/>
			) : (
				<MediaList
					query={list}
					emptyTitle={
						searching ? t("search.noResults") : t("search.libraryEmpty")
					}
					emptyDescription={
						searching
							? t("search.noResultsHint")
							: t("search.libraryEmptyAudioHint")
					}
					emptyTestID={searching ? "audio-search-empty" : "audio-empty"}
					onPressItem={onPressItem}
					onMenuItem={setActionsMedia}
				/>
			)}
			<MediaActionsSheet
				media={actionsMedia}
				onClose={() => setActionsMedia(null)}
			/>
		</Screen>
	);
}

const styles = StyleSheet.create({
	playlist: {
		flexDirection: "row",
		alignItems: "center",
		justifyContent: "space-between",
		borderWidth: 1,
	},
	playlistLeft: { flexDirection: "row", alignItems: "center" },
	playlistTitle: { fontSize: 16, fontWeight: "600" },
	pressed: { opacity: 0.7 },
});
