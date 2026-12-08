import {
	Alert,
	Button,
	Modal,
	NumberInput,
	Stack,
	TextInput,
} from "@mantine/core";
import { useTranslation } from "react-i18next";

export type WorkEditModalProps = {
	opened: boolean;
	error: string | null;
	title: string;
	description: string;
	coverURL: string;
	year: number | string;
	onClose: () => void;
	onTitleChange: (value: string) => void;
	onDescriptionChange: (value: string) => void;
	onCoverURLChange: (value: string) => void;
	onYearChange: (value: number | string) => void;
	onSave: () => void;
};

export function WorkEditModal({
	opened,
	error,
	title,
	description,
	coverURL,
	year,
	onClose,
	onTitleChange,
	onDescriptionChange,
	onCoverURLChange,
	onYearChange,
	onSave,
}: WorkEditModalProps) {
	const { t } = useTranslation();
	return (
		<Modal opened={opened} onClose={onClose} title={t("catalog.admin.edit")}>
			<Stack>
				{error && <Alert color="red">{error}</Alert>}
				<TextInput
					label={t("catalog.admin.title")}
					value={title}
					onChange={(event) => onTitleChange(event.currentTarget.value)}
				/>
				<TextInput
					label={t("catalog.admin.description")}
					value={description}
					onChange={(event) => onDescriptionChange(event.currentTarget.value)}
				/>
				<TextInput
					label={t("catalog.admin.coverURL")}
					value={coverURL}
					onChange={(event) => onCoverURLChange(event.currentTarget.value)}
				/>
				<NumberInput
					label={t("catalog.admin.year")}
					value={year}
					onChange={onYearChange}
					min={0}
				/>
				<Button onClick={onSave}>{t("catalog.admin.save")}</Button>
			</Stack>
		</Modal>
	);
}
