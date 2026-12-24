import Ionicons from "@expo/vector-icons/Ionicons";
import type { Media } from "@flux/shared";
import type { ComponentProps } from "react";
import { useEffect, useRef, useState } from "react";
import { Animated, Pressable, StyleSheet, Text } from "react-native";
import { saveMediaFile } from "../downloads/saveMediaFile";
import { t } from "../i18n";
import { useTheme } from "../theme/ThemeProvider";
import { usePressScale } from "../theme/usePressScale";
import { useReducedMotion } from "../theme/useReducedMotion";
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
	const reduced = useReducedMotion();
	const [status, setStatus] = useState<"idle" | "saving" | "done">("idle");
	const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
	const press = usePressScale(status === "idle");
	const saving = status === "saving";
	const done = status === "done";
	const label = done ? t("media.savedFile") : t("media.saveFile");
	useEffect(
		() => () => {
			if (timer.current !== null) clearTimeout(timer.current);
		},
		[],
	);
	const onPress = async () => {
		if (status !== "idle") {
			return;
		}
		if (timer.current !== null) {
			clearTimeout(timer.current);
			timer.current = null;
		}
		setStatus("saving");
		const ok = await saveMediaFile(media);
		if (!ok) {
			setStatus("idle");
			return;
		}
		setStatus("done");
		timer.current = setTimeout(
			() => {
				timer.current = null;
				setStatus("idle");
			},
			reduced ? 900 : 1600,
		);
	};
	const accent = done ? colors.accent : colors.text;
	return (
		<Animated.View style={[press.scaleStyle, { alignSelf: "center" }]}>
			<Pressable
				accessibilityRole="button"
				accessibilityLabel={label}
				accessibilityState={{ disabled: saving, selected: done }}
				disabled={saving}
				onPress={() => void onPress()}
				onPressIn={press.onPressIn}
				onPressOut={press.onPressOut}
				testID={testID}
				hitSlop={4}
				style={({ pressed }) => [
					styles.button,
					{
						backgroundColor: colors.surface,
						borderColor: done ? colors.accent : colors.borderStrong,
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
					name={(done ? "checkmark" : "download-outline") satisfies IoniconName}
					size={18}
					color={accent}
				/>
				<Text style={[styles.label, { color: accent }]}>{label}</Text>
			</Pressable>
		</Animated.View>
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
