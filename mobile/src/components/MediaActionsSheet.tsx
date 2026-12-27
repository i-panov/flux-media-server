import Ionicons from "@expo/vector-icons/Ionicons";
import type { Media } from "@flux/shared";
import { router } from "expo-router";
import type { ComponentProps } from "react";
import { useState } from "react";
import { Alert, Pressable, StyleSheet, Text, View } from "react-native";
import { useDeleteMedia } from "../api/media";
import { useSession } from "../auth/session";
import { LEGACY_COLLECTIONS_ENABLED } from "../collections/legacy";
import {
	useDownloadActions,
	useDownloadIndicator,
} from "../downloads/DownloadProvider";
import { saveMediaFile } from "../downloads/saveMediaFile";
import { t } from "../i18n";
import { useTheme } from "../theme/ThemeProvider";
import { tvCapabilities } from "../tv/profile";
import { AddToCollectionSheet } from "./AddToCollectionSheet";
import { AppSheet } from "./AppSheet";
import { ChangeCoverSheet } from "./ChangeCoverSheet";
import { ClipSheet } from "./ClipSheet";
import { TagsSheet } from "./TagsSheet";

type IoniconName = ComponentProps<typeof Ionicons>["name"];

function ActionRow({
	icon,
	label,
	onPress,
	danger = false,
	divider = false,
}: {
	icon: IoniconName;
	label: string;
	onPress: () => void;
	danger?: boolean;
	divider?: boolean;
}) {
	const { colors, radii, spacing } = useTheme();
	return (
		<>
			{divider && (
				<View
					style={[
						styles.divider,
						{ backgroundColor: colors.border, marginVertical: spacing.xs },
					]}
				/>
			)}
			<Pressable
				accessibilityRole="button"
				accessibilityLabel={label}
				onPress={onPress}
				hitSlop={4}
				style={({ pressed }) => [
					styles.row,
					{
						gap: spacing.md,
						paddingHorizontal: spacing.sm,
						borderRadius: radii.sm,
						backgroundColor: pressed ? colors.surfaceMuted : "transparent",
					},
				]}
			>
				<View
					style={[styles.iconCircle, { backgroundColor: colors.surfaceMuted }]}
				>
					<Ionicons
						name={icon}
						size={20}
						color={danger ? colors.danger : colors.text}
					/>
				</View>
				<Text
					style={[
						styles.rowLabel,
						{ color: danger ? colors.danger : colors.text },
					]}
				>
					{label}
				</Text>
			</Pressable>
		</>
	);
}

// Строки скачивания вынесены отдельно: хук прогресса и три ветки состояния
// не раздувают основной компонент меню.
function DownloadRows({
	media,
	onClose,
	onAddToCollection,
}: {
	media: Media;
	onClose: () => void;
	onAddToCollection: () => void;
}) {
	const indicator = useDownloadIndicator(media.id);
	const actions = useDownloadActions();
	if (!tvCapabilities.canDownload) return null;
	const downloadLabel =
		indicator === null
			? t("downloads.download")
			: indicator.status === "downloading"
				? t("downloads.downloading")
				: indicator.status === "error"
					? t("downloads.retry")
					: t("downloads.downloaded");
	const onDownloadPress = () => {
		if (indicator === null) {
			actions.start(media);
		} else if (indicator.status === "downloading") {
			actions.cancel(media.id);
		} else if (indicator.status === "error") {
			actions.retry(media);
		} else {
			Alert.alert(t("downloads.deleteTitle"), t("downloads.deleteConfirm"), [
				{ text: t("common.cancel"), style: "cancel" },
				{
					text: t("downloads.delete"),
					style: "destructive",
					onPress: () => actions.remove(media.id),
				},
			]);
		}
		onClose();
	};
	return (
		<>
			<ActionRow
				icon={
					indicator?.status === "downloaded"
						? "checkmark-circle-outline"
						: "cloud-download-outline"
				}
				label={downloadLabel}
				onPress={onDownloadPress}
			/>
			<ActionRow
				icon="download-outline"
				label={t("media.saveFile")}
				onPress={() => {
					onClose();
					void saveMediaFile(media);
				}}
			/>
			{LEGACY_COLLECTIONS_ENABLED && media.type !== "image" && (
				<ActionRow
					icon="folder-open-outline"
					label={t("collections.addTitle")}
					onPress={onAddToCollection}
				/>
			)}
		</>
	);
}

export function MediaActionsSheet({
	media,
	onClose,
}: {
	media: Media | null;
	onClose: () => void;
}) {
	const session = useSession();
	const remove = useDeleteMedia();
	const [coverOpen, setCoverOpen] = useState(false);
	const [collectionOpen, setCollectionOpen] = useState(false);
	const [tagsOpen, setTagsOpen] = useState(false);
	const [clipOpen, setClipOpen] = useState(false);
	if (media === null) return null;
	const admin = session.data?.is_admin === true;

	const confirmDelete = () => {
		Alert.alert(t("media.deleteTitle"), t("media.deleteConfirm"), [
			{ text: t("common.cancel"), style: "cancel" },
			{
				text: t("media.delete"),
				style: "destructive",
				onPress: () => {
					remove.mutate(media.id, {
						onSuccess: onClose,
						onError: () =>
							Alert.alert(t("common.error"), t("media.deleteError")),
					});
				},
			},
		]);
	};
	const editMetadata = () => {
		onClose();
		router.push(`/media/${media.id}/edit`);
	};
	const openSource = () => {
		onClose();
		router.push(`/video/${media.source_media_id ?? 0}`);
	};

	return (
		<>
			<AppSheet
				visible
				onClose={onClose}
				title={media.title}
				subtitle={t("media.actions")}
				testID="media-actions-sheet"
			>
				<DownloadRows
					media={media}
					onClose={onClose}
					onAddToCollection={() => setCollectionOpen(true)}
				/>
				<AdminRows
					media={media}
					admin={admin}
					onEdit={editMetadata}
					onCover={() => setCoverOpen(true)}
					onTags={() => setTagsOpen(true)}
					onClip={() => setClipOpen(true)}
					onSource={openSource}
				/>
				{admin && tvCapabilities.canDelete && (
					<ActionRow
						icon="trash-outline"
						label={t("media.delete")}
						onPress={confirmDelete}
						danger
						divider
					/>
				)}
			</AppSheet>
			{clipOpen && (
				<ClipSheet
					media={media}
					position={0}
					duration={media.duration}
					onClose={() => setClipOpen(false)}
				/>
			)}
			{tagsOpen && (
				<TagsSheet
					entity="media"
					id={media.id}
					title={media.title}
					onClose={() => setTagsOpen(false)}
				/>
			)}
			<ChangeCoverSheet
				visible={coverOpen}
				media={media}
				onClose={() => setCoverOpen(false)}
				onUploaded={() => setCoverOpen(false)}
			/>
			{LEGACY_COLLECTIONS_ENABLED && media.type !== "image" && (
				<AddToCollectionSheet
					visible={collectionOpen}
					mediaId={media.id}
					type={media.type === "audio" ? "audio" : "video"}
					onClose={() => setCollectionOpen(false)}
				/>
			)}
		</>
	);
}

function AdminRows({
	media,
	admin,
	onEdit,
	onCover,
	onTags,
	onClip,
	onSource,
}: {
	media: Media;
	admin: boolean;
	onEdit: () => void;
	onCover: () => void;
	onTags: () => void;
	onClip: () => void;
	onSource: () => void;
}) {
	if (!admin) return null;
	const isAudioOrVideo = media.type === "video" || media.type === "audio";
	const hasSource = (media.source_media_id ?? 0) > 0;
	return (
		<>
			{tvCapabilities.canEditMetadata && (
				<ActionRow
					icon="create-outline"
					label={t("metadata.edit")}
					onPress={onEdit}
					divider
				/>
			)}
			{tvCapabilities.canChangeCover && media.type !== "image" && (
				<ActionRow
					icon="image-outline"
					label={t("cover.change")}
					onPress={onCover}
				/>
			)}
			{isAudioOrVideo && (
				<ActionRow
					icon="cut-outline"
					label={t("clip.submit")}
					onPress={onClip}
				/>
			)}
			{hasSource && (
				<ActionRow
					icon="film-outline"
					label={t("audio.sourceVideo")}
					onPress={onSource}
				/>
			)}
			{media.type !== "image" && (
				<ActionRow
					icon="pricetags-outline"
					label={t("tags.title")}
					onPress={onTags}
				/>
			)}
		</>
	);
}

const styles = StyleSheet.create({
	row: {
		flexDirection: "row",
		alignItems: "center",
		minHeight: 52,
	},
	iconCircle: {
		width: 36,
		height: 36,
		borderRadius: 18,
		alignItems: "center",
		justifyContent: "center",
	},
	rowLabel: { flex: 1, fontSize: 16, fontWeight: "500" },
	divider: { height: StyleSheet.hairlineWidth },
});
