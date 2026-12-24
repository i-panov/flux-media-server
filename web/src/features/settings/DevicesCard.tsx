import {
	ActionIcon,
	Badge,
	Button,
	Card,
	Group,
	Modal,
	Skeleton,
	Stack,
	Text,
	TextInput,
	Title,
	Tooltip,
} from "@mantine/core";
import { Link } from "@tanstack/react-router";
import { Check, Pencil, X } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
	useDevicesQuery,
	useRenameDeviceMutation,
	useRevokeDeviceMutation,
} from "../../api/session";
import { useTVMode } from "../../features/tv/useTVMode";

function formatDeviceDate(value: string): string {
	const date = new Date(value);
	if (Number.isNaN(date.getTime())) return value;
	return new Intl.DateTimeFormat(undefined, {
		dateStyle: "medium",
		timeStyle: "short",
	}).format(date);
}

const REVOKE_KEY = "devices.revoke" as const;
const CONFIRM_KEY = "devices.confirm" as const;
const CANCEL_KEY = "common.cancel" as const;

function RevokeDeviceModal({
	deviceName,
	pending,
	onClose,
	onConfirm,
}: {
	deviceName: string | null;
	pending: boolean;
	onClose: () => void;
	onConfirm: () => void;
}) {
	const { t } = useTranslation();
	return (
		<Modal
			opened={deviceName !== null}
			onClose={() => {
				if (!pending) onClose();
			}}
			title={t(REVOKE_KEY)}
			centered
		>
			<Stack gap="md">
				<Text size="sm">{t(CONFIRM_KEY)}</Text>
				{deviceName !== null && (
					<Text size="sm" fw={600}>
						{deviceName}
					</Text>
				)}
				<Group justify="flex-end">
					<Button variant="default" disabled={pending} onClick={onClose}>
						{t(CANCEL_KEY)}
					</Button>
					<Button color="red" loading={pending} onClick={onConfirm}>
						{t(REVOKE_KEY)}
					</Button>
				</Group>
			</Stack>
		</Modal>
	);
}

export function DevicesCard() {
	const { t } = useTranslation();
	const { capabilities } = useTVMode();
	const devices = useDevicesQuery();
	const revoke = useRevokeDeviceMutation();
	const rename = useRenameDeviceMutation();
	const [editing, setEditing] = useState<string | null>(null);
	const [draft, setDraft] = useState("");
	const [error, setError] = useState<string | null>(null);
	const [revokeTarget, setRevokeTarget] = useState<{
		id: string;
		name: string;
	} | null>(null);

	const startRename = (deviceId: string, name: string) => {
		setEditing(deviceId);
		setDraft(name);
		setError(null);
	};

	const saveRename = () => {
		if (editing === null) return;
		rename.mutate(
			{ deviceId: editing, name: draft.trim() },
			{
				onSuccess: () => {
					setEditing(null);
					setError(null);
				},
				onError: () => setError(t("devices.renameError")),
			},
		);
	};

	return (
		<Card withBorder padding="lg" radius="md" h="100%">
			<Stack gap="md">
				<Group
					justify="space-between"
					align="center"
					wrap="wrap"
					className="devices-card-head"
				>
					<Title order={2} size="h4">
						{t("devices.title")}
					</Title>
					{capabilities.canEditMetadata && (
						<Button
							component={Link}
							to="/activate"
							variant="light"
							size="xs"
							w={{ base: "100%", sm: "auto" }}
						>
							{t("auth.activateTitle")}
						</Button>
					)}
				</Group>
				{devices.isPending && (
					<Stack gap="xs">
						<Skeleton height={42} radius="sm" />
						<Skeleton height={42} radius="sm" />
					</Stack>
				)}
				{devices.isError && !devices.data && (
					<Group gap="xs">
						<Text size="sm" c="dimmed">
							{t("common.error")}
						</Text>
						<Button
							size="xs"
							variant="light"
							onClick={() => void devices.refetch()}
						>
							{t("common.retry")}
						</Button>
					</Group>
				)}
				{devices.data?.length === 0 && (
					<Text size="sm" c="dimmed">
						{t("devices.empty")}
					</Text>
				)}
				{error !== null && (
					<Text size="sm" c="red">
						{error}
					</Text>
				)}
				{devices.data?.map((device) => (
					<Group
						key={device.device_id}
						justify="space-between"
						wrap="wrap"
						className="devices-row"
					>
						<Stack gap={2} style={{ flex: 1, minWidth: 0 }}>
							{editing === device.device_id ? (
								<Group gap="xs" wrap="nowrap">
									<TextInput
										size="xs"
										value={draft}
										maxLength={80}
										autoFocus
										onChange={(event) => setDraft(event.currentTarget.value)}
										onKeyDown={(event) => {
											if (event.key === "Enter") saveRename();
											if (event.key === "Escape") setEditing(null);
										}}
									/>
									<Tooltip label={t("common.save")} withArrow>
										<ActionIcon
											size="sm"
											color="green"
											aria-label={t("common.save")}
											onClick={saveRename}
											loading={rename.isPending}
										>
											<Check size={14} />
										</ActionIcon>
									</Tooltip>
									<Tooltip label={t(CANCEL_KEY)} withArrow>
										<ActionIcon
											size="sm"
											variant="subtle"
											aria-label={t(CANCEL_KEY)}
											onClick={() => setEditing(null)}
										>
											<X size={14} />
										</ActionIcon>
									</Tooltip>
								</Group>
							) : (
								<Group gap="xs" wrap="wrap">
									<Text size="sm" fw={600} style={{ wordBreak: "break-word" }}>
										{device.device_name}
									</Text>
									{device.current && (
										<Badge size="xs" color="green" variant="light">
											{t("devices.current")}
										</Badge>
									)}
									{capabilities.canEditMetadata && (
										<Tooltip label={t("devices.rename")} withArrow>
											<ActionIcon
												size="xs"
												variant="subtle"
												aria-label={t("devices.rename")}
												onClick={() =>
													startRename(device.device_id, device.device_name)
												}
											>
												<Pencil size={12} />
											</ActionIcon>
										</Tooltip>
									)}
									{device.platform !== "" && device.platform !== "unknown" && (
										<Badge size="xs" variant="light">
											{device.platform}
										</Badge>
									)}
								</Group>
							)}
							<Text size="xs" c="dimmed">
								{formatDeviceDate(device.last_used_at ?? device.created_at)}
							</Text>
						</Stack>
						{capabilities.canEditMetadata && (
							<Button
								variant="subtle"
								color="red"
								size="xs"
								loading={
									revoke.isPending && revoke.variables === device.device_id
								}
								onClick={() => {
									setRevokeTarget({
										id: device.device_id,
										name: device.device_name,
									});
								}}
							>
								{t(REVOKE_KEY)}
							</Button>
						)}
					</Group>
				))}
			</Stack>
			<RevokeDeviceModal
				deviceName={revokeTarget?.name ?? null}
				pending={revoke.isPending}
				onClose={() => setRevokeTarget(null)}
				onConfirm={() => {
					if (revokeTarget === null) return;
					revoke.mutate(revokeTarget.id, {
						onSuccess: () => setRevokeTarget(null),
					});
				}}
			/>
		</Card>
	);
}
