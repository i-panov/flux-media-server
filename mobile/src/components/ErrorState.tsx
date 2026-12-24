import Ionicons from "@expo/vector-icons/Ionicons";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { t, useLanguage } from "../i18n";
import { useTheme } from "../theme/ThemeProvider";

interface ErrorStateProps {
	title?: string;
	description?: string;
	onRetry?: () => void;
	retryLabel?: string;
	retryTestID?: string;
	testID?: string;
	compact?: boolean;
}

export function ErrorState({
	title,
	description,
	onRetry,
	retryLabel,
	retryTestID = "error-retry",
	testID = "error-state",
	compact = false,
}: ErrorStateProps) {
	useLanguage();
	const { colors, radii, spacing } = useTheme();
	const label = retryLabel ?? t("common.retry");
	const iconSize = compact ? 44 : 64;

	return (
		<View
			style={[
				styles.container,
				{ gap: spacing.sm, padding: compact ? spacing.lg : spacing.xl },
			]}
			testID={testID}
		>
			<View
				style={[
					styles.iconCircle,
					{
						width: iconSize,
						height: iconSize,
						borderRadius: iconSize / 2,
						backgroundColor: colors.surfaceMuted,
					},
				]}
			>
				<Ionicons
					name="alert-circle-outline"
					size={compact ? 24 : 32}
					color={colors.danger}
					accessibilityElementsHidden
				/>
			</View>
			<View style={[styles.copy, { gap: spacing.xs }]}>
				<Text style={[styles.title, { color: colors.text }]}>
					{title ?? t("common.error")}
				</Text>
				{description !== undefined && (
					<Text style={[styles.description, { color: colors.textMuted }]}>
						{description}
					</Text>
				)}
			</View>
			{onRetry !== undefined && (
				<Pressable
					accessibilityRole="button"
					accessibilityLabel={label}
					onPress={onRetry}
					testID={retryTestID}
					hitSlop={4}
					style={({ pressed }) => [
						styles.retry,
						{ borderColor: colors.accent, borderRadius: radii.pill },
						pressed && styles.pressed,
					]}
				>
					<Text style={[styles.retryLabel, { color: colors.accent }]}>
						{label}
					</Text>
				</Pressable>
			)}
		</View>
	);
}

const styles = StyleSheet.create({
	container: {
		flex: 1,
		alignItems: "center",
		justifyContent: "center",
	},
	iconCircle: { alignItems: "center", justifyContent: "center" },
	copy: { alignItems: "center", maxWidth: 340 },
	title: { fontSize: 18, fontWeight: "700", textAlign: "center" },
	description: { fontSize: 14, textAlign: "center", lineHeight: 20 },
	retry: {
		marginTop: 8,
		paddingHorizontal: 20,
		minHeight: 44,
		alignItems: "center",
		justifyContent: "center",
		borderWidth: 1,
	},
	retryLabel: { fontSize: 14, fontWeight: "600" },
	pressed: { opacity: 0.75 },
});
