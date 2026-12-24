import Ionicons from "@expo/vector-icons/Ionicons";
import type { ReactNode } from "react";
import {
	KeyboardAvoidingView,
	Modal,
	Platform,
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
import { sheetAnimationType } from "./appSheetMotion";

// Единый bottom sheet приложения: slide-up, ручка, safe-area, скролл и
// возврат фокуса. При reduced motion открывается без анимации.
export function AppSheet({
	visible,
	onClose,
	title,
	subtitle,
	headerAction,
	children,
	testID = "app-sheet",
	closeTestID,
	backdropTestID,
}: {
	visible: boolean;
	onClose: () => void;
	title?: string;
	subtitle?: string;
	headerAction?: ReactNode;
	children: ReactNode;
	testID?: string;
	closeTestID?: string;
	backdropTestID?: string;
}) {
	const { colors } = useTheme();
	const reduced = useReducedMotion();
	const insets = useSafeAreaInsets();
	return (
		<Modal
			visible={visible}
			transparent
			statusBarTranslucent
			animationType={sheetAnimationType(reduced)}
			onRequestClose={onClose}
		>
			<KeyboardAvoidingView
				style={styles.keyboard}
				behavior={Platform.OS === "ios" ? "padding" : undefined}
			>
				<View style={styles.root} testID={testID}>
					<Pressable
						testID={backdropTestID}
						style={[
							StyleSheet.absoluteFill,
							{ backgroundColor: colors.overlay },
						]}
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
							{headerAction}
							<Pressable
								accessibilityRole="button"
								accessibilityLabel={t("common.close")}
								onPress={onClose}
								hitSlop={8}
								testID={closeTestID ?? `${testID}-close`}
								style={({ pressed }) => [
									styles.close,
									{ backgroundColor: colors.surfaceMuted },
									pressed && styles.pressed,
								]}
							>
								<Ionicons name="close" size={20} color={colors.text} />
							</Pressable>
						</View>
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
			</KeyboardAvoidingView>
		</Modal>
	);
}

const styles = StyleSheet.create({
	keyboard: { flex: 1 },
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
