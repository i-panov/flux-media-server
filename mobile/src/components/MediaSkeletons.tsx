import { StyleSheet, View } from "react-native";
import { useTheme } from "../theme/ThemeProvider";

// Skeleton-карточки повторяют геометрию MediaCard (16:9 + две строки),
// чтобы после загрузки сетка не прыгала и не мигала спиннером.
export function MediaGridSkeleton({
	count = 6,
	square = false,
}: {
	count?: number;
	square?: boolean;
}) {
	const { colors, radii, spacing } = useTheme();
	const aspect = square ? 1 : 16 / 9;
	return (
		<View
			style={[styles.grid, { gap: spacing.md }]}
			testID="media-grid-skeleton"
		>
			{Array.from({ length: count }, (_, index) => (
				<View
					// biome-ignore lint/suspicious/noArrayIndexKey: skeleton placeholder
					key={index}
					style={[
						styles.card,
						{
							width: "48%",
							backgroundColor: colors.surface,
							borderColor: colors.border,
							borderRadius: radii.md,
						},
					]}
				>
					<View
						style={[
							styles.cover,
							{
								aspectRatio: aspect,
								backgroundColor: colors.surfaceMuted,
								borderTopLeftRadius: radii.md,
								borderTopRightRadius: radii.md,
							},
						]}
					/>
					<View style={[styles.body, { padding: spacing.sm, gap: spacing.xs }]}>
						<View
							style={[
								styles.line,
								{ width: "82%", backgroundColor: colors.surfaceMuted },
							]}
						/>
						<View
							style={[
								styles.lineShort,
								{ width: "52%", backgroundColor: colors.surfaceMuted },
							]}
						/>
					</View>
				</View>
			))}
		</View>
	);
}

export function MediaListSkeleton({ count = 7 }: { count?: number }) {
	const { colors, radii, spacing } = useTheme();
	return (
		<View style={{ gap: spacing.sm }} testID="media-list-skeleton">
			{Array.from({ length: count }, (_, index) => (
				<View
					// biome-ignore lint/suspicious/noArrayIndexKey: skeleton placeholder
					key={index}
					style={[
						styles.row,
						{
							gap: spacing.md,
							padding: spacing.md,
							borderColor: colors.border,
							backgroundColor: colors.surface,
							borderRadius: radii.md,
						},
					]}
				>
					<View
						style={[
							styles.coverSquare,
							{ backgroundColor: colors.surfaceMuted, borderRadius: radii.sm },
						]}
					/>
					<View style={{ flex: 1, gap: spacing.xs }}>
						<View
							style={[
								styles.line,
								{ width: "72%", backgroundColor: colors.surfaceMuted },
							]}
						/>
						<View
							style={[
								styles.lineShort,
								{ width: "42%", backgroundColor: colors.surfaceMuted },
							]}
						/>
					</View>
				</View>
			))}
		</View>
	);
}

const styles = StyleSheet.create({
	grid: {
		flexDirection: "row",
		flexWrap: "wrap",
		justifyContent: "space-between",
	},
	card: { borderWidth: 1, overflow: "hidden" },
	cover: { width: "100%" },
	body: {},
	line: { height: 14, borderRadius: 4 },
	lineShort: { height: 11, borderRadius: 4 },
	row: { flexDirection: "row", alignItems: "center", borderWidth: 1 },
	coverSquare: { width: 48, height: 48 },
});
