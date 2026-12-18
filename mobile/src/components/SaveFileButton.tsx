import Ionicons from "@expo/vector-icons/Ionicons";
import type { Media } from "@flux/shared";
import type { ComponentProps } from "react";
import { useState } from "react";
import { Pressable, StyleSheet, Text } from "react-native";
import { saveMediaFile } from "../downloads/saveMediaFile";
import { t } from "../i18n";
import { useTheme } from "../theme/ThemeProvider";
import { DownloadButton } from "./DownloadButton";

type IoniconName = ComponentProps<typeof Ionicons>["name"];

// Кнопки скачивания видео на экране деталей: офлайн во внутренний кэш
// приложения (DownloadButton) и «как файл» в системный share sheet —
// разные действия, обе видны, чтобы их не путали.
export function VideoDownloadActions({ media }: { media: Media }) {
	return (
		<>
			<DownloadButton media={media} testID="video-detail-download" />
			<SaveFileButton media={media} testID="video-detail-save-file" />
		</>
	);
}

// «Скачать как файл»: оригинал уходит в системный share sheet (Android —
// «Сохранить в Files», iOS — Files). Стиль повторяет ряд действий экрана
// видео и DownloadButton, чтобы кнопка не выбивалась.
export function SaveFileButton({
	media,
	testID = "save-file-button",
}: {
	media: Media;
	testID?: string;
}) {
	const { colors, radii, spacing } = useTheme();
	const [saving, setSaving] = useState(false);
	const label = t("media.saveFile");
	const onPress = async () => {
		if (saving) {
			return;
		}
		setSaving(true);
		try {
			await saveMediaFile(media);
		} finally {
			setSaving(false);
		}
	};
	return (
		<Pressable
			accessibilityRole="button"
			accessibilityLabel={label}
			accessibilityState={{ disabled: saving }}
			disabled={saving}
			onPress={() => void onPress()}
			testID={testID}
			hitSlop={4}
			style={({ pressed }) => [
				styles.button,
				{
					backgroundColor: colors.surface,
					borderColor: colors.borderStrong,
					borderRadius: radii.sm,
					gap: spacing.xs,
					paddingHorizontal: spacing.md,
					paddingVertical: spacing.sm,
				},
				saving && styles.saving,
				pressed && styles.pressed,
			]}
		>
			<Ionicons
				name={"download-outline" satisfies IoniconName}
				size={18}
				color={colors.text}
			/>
			<Text style={[styles.label, { color: colors.text }]}>{label}</Text>
		</Pressable>
	);
}

const styles = StyleSheet.create({
	button: {
		flexDirection: "row",
		alignSelf: "center",
		alignItems: "center",
		justifyContent: "center",
		minHeight: 44,
		borderWidth: 1,
	},
	label: { fontSize: 14, fontWeight: "600" },
	saving: { opacity: 0.5 },
	pressed: { opacity: 0.7 },
});
