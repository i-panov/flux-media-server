import {
	Alert,
	Button,
	Modal,
	NumberInput,
	Stack,
	TextInput,
} from "@mantine/core";
import { useTranslation } from "react-i18next";

export type WorkSeasonModalProps = {
	opened: boolean;
	error: string | null;
	seasonNumber: number | string;
	seasonTitle: string;
	createPending: boolean;
	onClose: () => void;
	onSeasonNumberChange: (value: number | string) => void;
	onSeasonTitleChange: (value: string) => void;
	onCreate: () => void;
};

export function WorkSeasonModal({
	opened,
	error,
	seasonNumber,
	seasonTitle,
	createPending,
	onClose,
	onSeasonNumberChange,
	onSeasonTitleChange,
	onCreate,
}: WorkSeasonModalProps) {
	const { t } = useTranslation();
	return (
		<Modal
			opened={opened}
			onClose={onClose}
			title={t("catalog.admin.newSeason")}
		>
			<Stack>
				{error && <Alert color="red">{error}</Alert>}
				<NumberInput
					label={t("catalog.admin.number")}
					value={seasonNumber}
					onChange={onSeasonNumberChange}
					min={0}
				/>
				<TextInput
					label={t("catalog.admin.title")}
					value={seasonTitle}
					onChange={(event) => onSeasonTitleChange(event.currentTarget.value)}
				/>
				<Button
					disabled={typeof seasonNumber !== "number" || createPending}
					onClick={onCreate}
				>
					{t("catalog.admin.create")}
				</Button>
			</Stack>
		</Modal>
	);
}
