import Ionicons from "@expo/vector-icons/Ionicons";
import { router } from "expo-router";
import {
	ActivityIndicator,
	FlatList,
	Pressable,
	StyleSheet,
	Text,
	View,
} from "react-native";
import { useFavoriteMediaQuery } from "../../src/api/favorites";
import { AuthGate } from "../../src/components/AuthGate";
import { EmptyState } from "../../src/components/EmptyState";
import { ErrorState } from "../../src/components/ErrorState";
import { Screen } from "../../src/components/Screen";
import { t, useLanguage } from "../../src/i18n";
import { AudioCover } from "../../src/player/AudioCover";
import { useAudioActions } from "../../src/player/AudioProvider";
import { useTheme } from "../../src/theme/ThemeProvider";

function closeFavorites(): void {
	if (router.canGoBack()) {
		router.back();
		return;
	}
	router.replace("/audio");
}

function FavoritesHeader() {
	const { colors } = useTheme();
	return (
		<View style={styles.header}>
			<Pressable
				accessibilityRole="button"
				accessibilityLabel={t("common.back")}
				onPress={closeFavorites}
				testID="favorites-back"
				hitSlop={8}
				style={({ pressed }) => [
					styles.headerButton,
					pressed && styles.pressed,
				]}
			>
				<Ionicons name="chevron-back" size={24} color={colors.text} />
			</Pressable>
			<Text style={[styles.headerTitle, { color: colors.text }]}>
				{t("favorites.title")}
			</Text>
			<View style={styles.headerButton} />
		</View>
	);
}

function FavoritesContent() {
	useLanguage();
	const { colors, spacing } = useTheme();
	const query = useFavoriteMediaQuery("audio");
	const { playQueue } = useAudioActions();
	const items = query.data ?? [];

	const header = <FavoritesHeader />;

	if (query.isPending) {
		return (
			<Screen testID="favorites-audio-screen" edges={["top", "bottom"]}>
				{header}
				<View style={styles.center}>
					<ActivityIndicator color={colors.accent} />
				</View>
			</Screen>
		);
	}

	if (query.isError && query.data === undefined) {
		return (
			<Screen testID="favorites-audio-screen" edges={["top", "bottom"]}>
				{header}
				<ErrorState
					title={t("audio.loadError")}
					onRetry={() => void query.refetch()}
					retryTestID="favorites-retry"
					testID="favorites-error"
				/>
			</Screen>
		);
	}

	if (items.length === 0) {
		return (
			<Screen testID="favorites-audio-screen" edges={["top", "bottom"]}>
				{header}
				<EmptyState
					title={t("favorites.title")}
					description={t("favorites.empty")}
					testID="favorites-empty"
				/>
			</Screen>
		);
	}

	return (
		<Screen testID="favorites-audio-screen" edges={["top", "bottom"]}>
			{header}
			<FlatList
				testID="favorites-audio-list"
				data={items}
				keyExtractor={(item) => String(item.id)}
				style={styles.fill}
				contentContainerStyle={{ gap: spacing.sm, paddingBottom: spacing.xl }}
				refreshing={query.isRefetching}
				onRefresh={() => void query.refetch()}
				renderItem={({ item, index }) => {
					const artists = item.artists.map((artist) => artist.name).join(", ");
					return (
						<Pressable
							accessibilityRole="button"
							accessibilityLabel={item.title}
							onPress={() => playQueue(items, index)}
							testID={`favorite-audio-row-${item.id}`}
							style={({ pressed }) => [
								styles.row,
								{
									gap: spacing.md,
									padding: spacing.md,
									borderColor: colors.border,
									backgroundColor: colors.surface,
								},
								pressed && styles.pressed,
							]}
						>
							<AudioCover media={item} size={48} />
							<View style={styles.info}>
								<Text
									numberOfLines={2}
									style={[styles.title, { color: colors.text }]}
								>
									{item.title}
								</Text>
								<Text
									numberOfLines={1}
									style={[styles.muted, { color: colors.textMuted }]}
								>
									{artists === "" ? t("audio.player.unknownArtist") : artists}
								</Text>
							</View>
						</Pressable>
					);
				}}
			/>
		</Screen>
	);
}

export default function FavoritesAudioScreen() {
	return (
		<AuthGate>
			<FavoritesContent />
		</AuthGate>
	);
}

const styles = StyleSheet.create({
	header: {
		flexDirection: "row",
		alignItems: "center",
		justifyContent: "space-between",
	},
	headerButton: {
		width: 44,
		height: 44,
		alignItems: "center",
		justifyContent: "center",
	},
	headerTitle: { fontSize: 18, fontWeight: "700" },
	fill: { flex: 1 },
	center: { flex: 1, alignItems: "center", justifyContent: "center" },
	row: {
		flexDirection: "row",
		alignItems: "center",
		borderWidth: 1,
		borderRadius: 10,
	},
	info: { flex: 1 },
	title: { fontSize: 16, fontWeight: "600" },
	muted: { fontSize: 13 },
	pressed: { opacity: 0.7 },
});
