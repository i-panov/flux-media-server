import type { ErrorBoundaryProps } from "expo-router";
import {
	Pressable,
	ScrollView,
	StyleSheet,
	Text,
	useColorScheme,
} from "react-native";
import { t, useLanguage } from "../i18n";
import { getThemeTokens } from "../theme/tokens";
import { resolveErrorMessage } from "./appError";

// Boundary может отрендериться вне ThemeProvider, где useTheme() бросает
// исключение, поэтому цвета берём из токенов по системной схеме напрямую.
export function AppErrorBoundary({ error, retry }: ErrorBoundaryProps) {
	useLanguage();
	const scheme = useColorScheme();
	const { colors, spacing, radii } = getThemeTokens(
		scheme === "dark" ? "dark" : "light",
	);
	// Заголовок уже сообщает об ошибке, поэтому пустое сообщение не дублируем.
	const message = resolveErrorMessage(error, "");

	return (
		<ScrollView
			accessibilityRole="alert"
			accessibilityLiveRegion="polite"
			style={[styles.container, { backgroundColor: colors.background }]}
			contentContainerStyle={[
				styles.content,
				{ gap: spacing.sm, padding: spacing.xl },
			]}
			testID="app-error-boundary"
		>
			<Text style={[styles.title, { color: colors.text }]}>
				{t("common.error")}
			</Text>
			{message !== "" && (
				<Text selectable style={[styles.message, { color: colors.textMuted }]}>
					{message}
				</Text>
			)}
			<Pressable
				accessibilityRole="button"
				accessibilityLabel={t("common.retry")}
				onPress={() => void retry()}
				testID="app-error-retry"
				hitSlop={8}
				style={({ pressed }) => [
					styles.retry,
					{
						borderColor: colors.accent,
						borderRadius: radii.pill,
						paddingHorizontal: spacing.lg,
					},
					pressed && styles.pressed,
				]}
			>
				<Text style={[styles.retryLabel, { color: colors.accent }]}>
					{t("common.retry")}
				</Text>
			</Pressable>
		</ScrollView>
	);
}

const styles = StyleSheet.create({
	container: {
		flex: 1,
	},
	content: {
		flexGrow: 1,
		alignItems: "center",
		justifyContent: "center",
	},
	title: { fontSize: 17, fontWeight: "600", textAlign: "center" },
	message: { fontSize: 14, textAlign: "center", lineHeight: 20 },
	retry: {
		marginTop: 8,
		minHeight: 44,
		alignItems: "center",
		justifyContent: "center",
		borderWidth: 1,
	},
	retryLabel: { fontSize: 14, fontWeight: "600" },
	pressed: { opacity: 0.7 },
});
