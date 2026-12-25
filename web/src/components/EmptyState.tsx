import {
	Button,
	Card,
	Group,
	Stack,
	Text,
	ThemeIcon,
	Title,
} from "@mantine/core";
import { Inbox, type LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

export function EmptyState({
	icon: Icon = Inbox,
	title,
	description,
	actionLabel,
	onAction,
	secondaryAction,
	compact = false,
	testID,
}: {
	icon?: LucideIcon;
	title: string;
	description?: string;
	actionLabel?: string;
	onAction?: () => void;
	secondaryAction?: ReactNode;
	compact?: boolean;
	testID?: string;
}) {
	return (
		<Card
			withBorder
			padding={compact ? "md" : "xl"}
			radius="lg"
			data-testid={testID}
			style={{ borderStyle: "dashed" }}
		>
			<Stack align="center" gap="sm">
				<ThemeIcon
					size={compact ? 38 : 48}
					radius="xl"
					variant="light"
					color="violet"
				>
					<Icon size={compact ? 20 : 24} aria-hidden="true" />
				</ThemeIcon>
				<Stack align="center" gap={4}>
					<Title order={3} size={compact ? "h5" : "h4"} ta="center">
						{title}
					</Title>
					{description !== undefined && description !== "" && (
						<Text size="sm" c="dimmed" ta="center" maw={480}>
							{description}
						</Text>
					)}
				</Stack>
				{(actionLabel !== undefined && onAction !== undefined) ||
				secondaryAction !== undefined ? (
					<Group gap="xs" justify="center" mt={4}>
						{actionLabel !== undefined && onAction !== undefined && (
							<Button variant="light" onClick={onAction}>
								{actionLabel}
							</Button>
						)}
						{secondaryAction}
					</Group>
				) : null}
			</Stack>
		</Card>
	);
}
