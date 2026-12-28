import { Alert, Pressable, StyleSheet, Text, View } from "react-native";
import {
	useCancelTranscode,
	useRetryTranscode,
	useTranscodesInfinite,
} from "../../api/admin";
import { t, useLanguage } from "../../i18n";
import { useTheme } from "../../theme/ThemeProvider";

function statusLabel(status: string): string {
	switch (status) {
		case "queued":
			return t("admin.queue.statusQueued");
		case "processing":
			return t("admin.queue.statusProcessing");
		case "done":
			return t("admin.queue.statusDone");
		case "error":
			return t("admin.queue.statusError");
		case "cancelled":
			return t("admin.queue.statusCancelled");
		default:
			return status;
	}
}

export function TranscodesPanel() {
	useLanguage();
	const { colors, radii, spacing } = useTheme();
	const rows = useTranscodesInfinite();
	const rowItems = rows.data?.pages.flatMap((page) => page.items) ?? [];
	const retry = useRetryTranscode();
	const cancel = useCancelTranscode();
	const errorLabel = t("common.error");
	if (rows.isPending) {
		return (
			<Text style={{ color: colors.textMuted }}>{t("common.loading")}</Text>
		);
	}
	if (rows.isError) {
		return <Text style={{ color: colors.danger }}>{errorLabel}</Text>;
	}
	if (rowItems.length === 0) {
		return (
			<Text style={{ color: colors.textMuted }}>{t("admin.queue.empty")}</Text>
		);
	}
	return (
		<View style={{ gap: spacing.sm }}>
			{rowItems.map((row) => (
				<View
					key={row.id}
					style={[
						styles.card,
						{
							borderColor: colors.border,
							borderRadius: radii.md,
							padding: spacing.sm,
							gap: 4,
						},
					]}
				>
					<Text style={{ color: colors.text }} numberOfLines={1}>
						{row.filename}
					</Text>
					<Text style={{ color: colors.textMuted }}>
						{statusLabel(row.status)} · {row.progress}%
					</Text>
					{(row.status === "processing" || row.status === "queued") && (
						<Pressable
							accessibilityRole="button"
							testID={`admin-transcode-cancel-${row.id}`}
							disabled={cancel.isPending}
							onPress={() =>
								cancel.mutate(row.id, {
									onError: () =>
										Alert.alert(t("admin.queue.title"), errorLabel),
								})
							}
						>
							<Text style={{ color: colors.danger }}>{t("common.cancel")}</Text>
						</Pressable>
					)}
					{row.status === "error" && (
						<View style={[styles.row, { gap: spacing.sm }]}>
							<Text style={{ color: colors.danger, flex: 1 }} numberOfLines={2}>
								{row.error ?? errorLabel}
							</Text>
							<Pressable
								accessibilityRole="button"
								testID={`admin-transcode-retry-${row.id}`}
								disabled={retry.isPending}
								onPress={() =>
									retry.mutate(row.id, {
										onError: () =>
											Alert.alert(t("admin.queue.title"), errorLabel),
									})
								}
							>
								<Text style={{ color: colors.accent }}>
									{t("common.retry")}
								</Text>
							</Pressable>
						</View>
					)}
				</View>
			))}
			{rows.hasNextPage && (
				<Pressable
					accessibilityRole="button"
					testID="admin-transcodes-more"
					disabled={rows.isFetchingNextPage}
					onPress={() => void rows.fetchNextPage()}
				>
					<Text style={{ color: colors.accent }}>
						{rows.isFetchingNextPage
							? t("common.loading")
							: t("common.showMore")}
					</Text>
				</Pressable>
			)}
		</View>
	);
}

const styles = StyleSheet.create({
	row: { flexDirection: "row", alignItems: "center" },
	card: { borderWidth: 1 },
});
