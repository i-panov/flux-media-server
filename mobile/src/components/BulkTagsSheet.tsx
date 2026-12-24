import { useState } from "react";
import {
	ActivityIndicator,
	Alert,
	Pressable,
	StyleSheet,
	Text,
	View,
} from "react-native";
import { useBulkMediaTags, useTags } from "../api/tags";
import { t, useLanguage } from "../i18n";
import { useTheme } from "../theme/ThemeProvider";
import { AppSheet } from "./AppSheet";

// Массовая разметка: выбрать тег и добавить/убрать его у всех выбранных.
export function BulkTagsSheet({
	mediaIDs,
	onClose,
}: {
	mediaIDs: number[];
	onClose: () => void;
}) {
	useLanguage();
	const { colors, radii, spacing } = useTheme();
	const tags = useTags();
	const bulk = useBulkMediaTags();
	const [tagID, setTagID] = useState<number | null>(null);
	const [add, setAdd] = useState(true);
	const selectedTag = (tags.data ?? []).find((tag) => tag.id === tagID);
	const tooMany = mediaIDs.length > 500;
	const canApply =
		tagID !== null && mediaIDs.length > 0 && !tooMany && !bulk.isPending;
	return (
		<AppSheet
			visible
			onClose={onClose}
			title={t("bulk.title", { count: mediaIDs.length })}
			testID="bulk-tags-sheet"
			closeTestID="bulk-tags-close"
		>
			<View style={[styles.wrap, { gap: spacing.xs }]}>
				{(tags.data ?? []).map((tag) => {
					const active = tag.id === tagID;
					return (
						<Pressable
							key={tag.id}
							accessibilityRole="button"
							accessibilityState={{ selected: active }}
							testID={`bulk-tag-${tag.id}`}
							onPress={() => setTagID(tag.id)}
							style={[
								styles.chip,
								{
									borderColor: active ? colors.accent : colors.border,
									backgroundColor: active
										? colors.surfaceMuted
										: colors.surface,
									borderRadius: radii.pill,
									paddingHorizontal: spacing.md,
									paddingVertical: spacing.sm,
								},
							]}
						>
							<Text style={{ color: active ? colors.accent : colors.text }}>
								{tag.name} · {t(`bulk.group.${tag.group}`)}
							</Text>
						</Pressable>
					);
				})}
			</View>
			<View style={[styles.row, { gap: spacing.sm, marginTop: spacing.sm }]}>
				{[
					{ value: true, label: t("bulk.add") },
					{ value: false, label: t("bulk.remove") },
				].map((mode) => (
					<Pressable
						key={String(mode.value)}
						accessibilityRole="button"
						accessibilityState={{ selected: add === mode.value }}
						onPress={() => setAdd(mode.value)}
						style={[
							styles.chip,
							{
								borderColor: add === mode.value ? colors.accent : colors.border,
								backgroundColor:
									add === mode.value ? colors.surfaceMuted : colors.surface,
								borderRadius: radii.pill,
								paddingHorizontal: spacing.md,
								paddingVertical: spacing.sm,
							},
						]}
					>
						<Text
							style={{
								color: add === mode.value ? colors.accent : colors.text,
							}}
						>
							{mode.label}
						</Text>
					</Pressable>
				))}
			</View>
			<Pressable
				accessibilityRole="button"
				disabled={!canApply}
				testID="bulk-tags-apply"
				onPress={() => {
					if (tagID === null) {
						return;
					}
					const apply = () =>
						bulk.mutate(
							{ mediaIDs, tagID, add },
							{
								onSuccess: onClose,
								onError: () =>
									Alert.alert(t("common.error"), t("tags.saveError")),
							},
						);
					// Format-тег заменяет формат у всех выбранных — спрашиваем.
					if (add && selectedTag?.group === "format") {
						Alert.alert(
							t("bulk.formatTitle"),
							t("bulk.formatBody", { name: selectedTag.name }),
							[
								{ text: t("common.cancel"), style: "cancel" },
								{ text: t("bulk.applyShort"), onPress: apply },
							],
						);
						return;
					}
					apply();
				}}
				style={[
					styles.apply,
					{
						backgroundColor: colors.accent,
						borderRadius: radii.md,
						opacity: canApply ? 1 : 0.5,
						marginTop: spacing.sm,
					},
				]}
			>
				{tooMany ? (
					<Text style={{ color: colors.onAccent, fontWeight: "600" }}>
						{t("bulk.tooMany")}
					</Text>
				) : bulk.isPending ? (
					<ActivityIndicator color={colors.onAccent} />
				) : (
					<Text style={{ color: colors.onAccent, fontWeight: "600" }}>
						{t("bulk.apply", { count: mediaIDs.length })}
					</Text>
				)}
			</Pressable>
		</AppSheet>
	);
}

const styles = StyleSheet.create({
	row: { flexDirection: "row", alignItems: "center" },
	wrap: { flexDirection: "row", flexWrap: "wrap" },
	chip: { borderWidth: 1, minHeight: 44, justifyContent: "center" },
	apply: { alignItems: "center", justifyContent: "center", minHeight: 48 },
});
