import { Alert, Button, Modal, NumberInput, Stack } from "@mantine/core";
import { useTranslation } from "react-i18next";
import { MediaPicker } from "./MediaPicker";

export type WorkEpisodeModalProps = {
	opened: boolean;
	error: string | null;
	episodeMedia: string | null;
	episodeNumber: number | string;
	onClose: () => void;
	onEpisodeMediaChange: (value: string | null) => void;
	onEpisodeNumberChange: (value: number | string) => void;
	onAdd: () => void;
};

export function WorkEpisodeModal({
	opened,
	error,
	episodeMedia,
	episodeNumber,
	onClose,
	onEpisodeMediaChange,
	onEpisodeNumberChange,
	onAdd,
}: WorkEpisodeModalProps) {
	const { t } = useTranslation();
	return (
		<Modal
			opened={opened}
			onClose={onClose}
			title={t("catalog.admin.newEpisode")}
		>
			<Stack>
				{error && <Alert color="red">{error}</Alert>}
				<MediaPicker
					label={t("catalog.admin.video")}
					value={episodeMedia}
					onChange={onEpisodeMediaChange}
				/>
				<NumberInput
					label={t("catalog.admin.episodeNumber")}
					value={episodeNumber}
					onChange={onEpisodeNumberChange}
					min={0}
				/>
				<Button disabled={episodeMedia === null} onClick={onAdd}>
					{t("catalog.admin.add")}
				</Button>
			</Stack>
		</Modal>
	);
}
