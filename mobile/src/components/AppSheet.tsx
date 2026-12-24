import Ionicons from "@expo/vector-icons/Ionicons";
import type { ReactNode } from "react";
import {
	Modal,
	Pressable,
	ScrollView,
	StyleSheet,
	Text,
	View,
} from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { t } from "../i18n";
import { useTheme } from "../theme/ThemeProvider";
import { radii, spacing } from "../theme/tokens";
import { useReducedMotion } from "../theme/useReducedMotion";

// Единый bottom sheet приложения: slide-up, ручка, safe-area, скролл и
// возврат фокуса. При reduced motion открывается без анимации.
export function AppSheet({
	visible,
	onClose,
	title,
	subtitle,
	children,
	testID = "app-sheet",
}: {
	visible: boolean;
	onClose: () => void;
	title?: string;
	subtitle?: string;
	children: ReactNode;
	testID?: string;
}) {
	const { colors } = useTheme();
	const reduced = useReducedMotion();
	const insets = useSafeAreaInsets();
	return (
		<Modal
			visible={visible}
			transparent
			statusBarTranslucent
			animationType={reduced ? "none" : "slide"}
			onRequestClose={onClose}
		>
			<View style={styles.root} testID={testID}>
				<Pressable
					style={[StyleSheet.absoluteFill, { backgroundColor: colors.overlay }]}
					onPress={onClose}
					accessibilityRole="button"
					accessibilityLabel={t("common.close")}
				/>
				<View
					accessibilityViewIsModal
					onAccessibilityEscape={onClose}
					style={[
						styles.sheet,
						{
							backgroundColor: colors.surface,
							borderColor: colors.border,
							borderTopLeftRadius: radii.lg,
							borderTopRightRadius: radii.lg,
							paddingBottom: Math.max(insets.bottom, spacing.lg),
						},
					]}
				>
					<View
						style={[styles.handle, { backgroundColor: colors.borderStrong }]}
					/>
					{(title !== undefined || subtitle !== undefined) && (
						<View style={styles.header}>
							<View style={styles.headerText}>
								{title !== undefined && (
									<Text
										numberOfLines={2}
										style={[styles.title, { color: colors.text }]}
									>
										{title}
									</Text>
								)}
								{subtitle !== undefined && (
									<Text
										numberOfLines={1}
										style={[styles.subtitle, { color: colors.textMuted }]}
									>
										{subtitle}
									</Text>
								)}
							</View>
							<Pressable
								accessibilityRole="button"
								accessibilityLabel={t("common.close")}
								onPress={onClose}
								hitSlop={8}
								testID={`${testID}-close`}
								style={({ pressed }) => [
									styles.close,
									{ backgroundColor: colors.surfaceMuted },
									pressed && styles.pressed,
								]}
							>
								<Ionicons name="close" size={20} color={colors.text} />
							</Pressable>
						</View>
					)}
					<ScrollView
						keyboardShouldPersistTaps="handled"
						keyboardDismissMode="on-drag"
						showsVerticalScrollIndicator={false}
						contentContainerStyle={[
							styles.content,
							{
								paddingHorizontal: spacing.lg,
								gap: spacing.xs,
							},
						]}
					>
						{children}
					</ScrollView>
				</View>
			</View>
		</Modal>
	);
}

const styles = StyleSheet.create({
	root: { flex: 1, justifyContent: "flex-end" },
	sheet: {
		maxHeight: "88%",
		borderTopWidth: 1,
		overflow: "hidden",
	},
	handle: {
		alignSelf: "center",
		width: 36,
		height: 4,
		borderRadius: 2,
		marginTop: spacing.sm,
	},
	header: {
		flexDirection: "row",
		alignItems: "center",
		gap: spacing.sm,
		paddingHorizontal: spacing.lg,
		paddingTop: spacing.md,
		paddingBottom: spacing.xs,
	},
	headerText: { flex: 1, gap: 2 },
	title: { fontSize: 18, fontWeight: "700" },
	subtitle: { fontSize: 13 },
	close: {
		width: 44,
		height: 44,
		borderRadius: 22,
		alignItems: "center",
		justifyContent: "center",
	},
	content: { paddingTop: spacing.xs },
	pressed: { opacity: 0.7 },
});
