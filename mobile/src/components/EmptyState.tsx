import Ionicons from "@expo/vector-icons/Ionicons";
import type { ComponentProps } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { useTheme } from "../theme/ThemeProvider";

type IoniconName = ComponentProps<typeof Ionicons>["name"];

interface EmptyStateProps {
	title: string;
	description?: string;
	actionLabel?: string;
	onActionPress?: () => void;
	icon?: IoniconName;
	compact?: boolean;
	testID?: string;
}

export function EmptyState({
	title,
	description,
	actionLabel,
	onActionPress,
	icon = "file-tray-outline",
	compact = false,
	testID = "empty-state",
}: EmptyStateProps) {
	const { colors, radii, spacing } = useTheme();
	const showAction = actionLabel !== undefined && onActionPress !== undefined;
	const iconSize = compact ? 44 : 64;

	return (
		<View
			style={[
				styles.container,
				{
					gap: spacing.sm,
					padding: compact ? spacing.lg : spacing.xl,
				},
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
					name={icon}
					size={compact ? 22 : 30}
					color={colors.accent}
					accessibilityElementsHidden
				/>
			</View>
			<View style={[styles.copy, { gap: spacing.xs }]}>
				<Text style={[styles.title, { color: colors.text }]}>{title}</Text>
				{description !== undefined && (
					<Text style={[styles.description, { color: colors.textMuted }]}>
						{description}
					</Text>
				)}
			</View>
			{showAction && (
				<Pressable
					accessibilityRole="button"
					accessibilityLabel={actionLabel}
					onPress={onActionPress}
					testID="empty-state-action"
					hitSlop={4}
					style={({ pressed }) => [
						styles.action,
						{ backgroundColor: colors.accent, borderRadius: radii.pill },
						pressed && styles.pressed,
					]}
				>
					<Text style={[styles.actionLabel, { color: colors.onAccent }]}>
						{actionLabel}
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
	action: {
		marginTop: 8,
		paddingHorizontal: 20,
		minHeight: 44,
		alignItems: "center",
		justifyContent: "center",
	},
	actionLabel: { fontSize: 14, fontWeight: "600" },
	pressed: { opacity: 0.75 },
});
