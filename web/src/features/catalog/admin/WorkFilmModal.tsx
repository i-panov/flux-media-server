import { Alert, Button, Modal, Stack } from "@mantine/core";
import { useTranslation } from "react-i18next";
import { MediaPicker } from "./MediaPicker";

export type WorkFilmModalProps = {
	opened: boolean;
	error: string | null;
	filmMedia: string | null;
	onClose: () => void;
	onFilmMediaChange: (value: string | null) => void;
	onAdd: () => void;
};

export function WorkFilmModal({
	opened,
	error,
	filmMedia,
	onClose,
	onFilmMediaChange,
	onAdd,
}: WorkFilmModalProps) {
	const { t } = useTranslation();
	return (
		<Modal opened={opened} onClose={onClose} title={t("catalog.admin.newFilm")}>
			<Stack>
				{error && <Alert color="red">{error}</Alert>}
				<MediaPicker
					label={t("catalog.admin.video")}
					value={filmMedia}
					onChange={onFilmMediaChange}
				/>
				<Button disabled={filmMedia === null} onClick={onAdd}>
					{t("catalog.admin.add")}
				</Button>
			</Stack>
		</Modal>
	);
}
