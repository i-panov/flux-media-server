import { Alert, Button, Group, Title } from "@mantine/core";
import { useTranslation } from "react-i18next";
import type { CatalogWork } from "../../../api/catalog";
import { TagEditor } from "../../tags/TagEditor";

export type WorkAdminHeaderProps = {
	work: CatalogWork;
	error: string | null;
	onEdit: () => void;
	onDelete: () => void;
};

export function WorkAdminHeader({
	work,
	error,
	onEdit,
	onDelete,
}: WorkAdminHeaderProps) {
	const { t } = useTranslation();
	return (
		<>
			<Title order={2} size="h4">
				{t("catalog.admin.manageWork")}
			</Title>
			{error && <Alert color="red">{error}</Alert>}
			<TagEditor entity="work" id={work.id} />
			<Group>
				<Button variant="default" onClick={onEdit}>
					{t("catalog.admin.edit")}
				</Button>
				<Button color="red" variant="light" onClick={onDelete}>
					{t("catalog.admin.delete")}
				</Button>
			</Group>
		</>
	);
}
