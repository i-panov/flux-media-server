import {
	Alert,
	Badge,
	Button,
	Card,
	Group,
	MultiSelect,
	SimpleGrid,
	Stack,
	Text,
	Title,
} from "@mantine/core";
import { Link } from "@tanstack/react-router";
import { Clapperboard } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useFranchisesInfinite } from "../../api/catalog";
import { useSession } from "../../api/session";
import { useTags } from "../../api/tags";
import { EmptyState } from "../../components/EmptyState";
import { CardGridSkeletons } from "../media/CardGridSkeletons";
import { clickFirstLink, useTVFocusable } from "../tv/tvFocus";
import { useTVMode } from "../tv/useTVMode";
import { CreateFranchiseButton } from "./admin/CreateFranchiseButton";

function FranchiseCard({
	id,
	name,
	coverURL,
	tags,
}: {
	id: number;
	name: string;
	coverURL: string;
	tags: Array<{ id: number; name: string }>;
}) {
	const { targetRef, tvMode } = useTVFocusable<HTMLDivElement>(
		`franchise-card-${id}`,
		clickFirstLink,
	);
	return (
		<div ref={targetRef} tabIndex={tvMode ? -1 : undefined}>
			<Link
				to="/franchises/$id"
				params={{ id: String(id) }}
				className="no-underline [color:inherit]"
			>
				<Card withBorder padding="sm" radius="md" h="100%">
					<Card.Section>
						{coverURL ? (
							<img
								src={coverURL}
								alt={name}
								loading="lazy"
								className="aspect-video w-full object-cover"
							/>
						) : (
							<div className="grid aspect-video w-full place-items-center bg-[var(--mantine-color-default-hover)]">
								<Clapperboard size={32} />
							</div>
						)}
					</Card.Section>
					<Text fw={600} mt="xs" lineClamp={2}>
						{name.trim() || `#${id}`}
					</Text>
					{tags.length > 0 && (
						<Group gap={4} mt={4}>
							{tags.slice(0, 3).map((tag) => (
								<Badge key={tag.id} size="xs" variant="light">
									{tag.name}
								</Badge>
							))}
						</Group>
					)}
				</Card>
			</Link>
		</div>
	);
}

export function FranchisesPage({ embedded = false }: { embedded?: boolean }) {
	const { t } = useTranslation();
	const [tagIDs, setTagIDs] = useState<string[]>([]);
	const tags = useTags();
	const filterTags = (tags.data ?? [])
		.filter((tag) => tag.group === "genre")
		.map((tag) => ({ value: String(tag.id), label: tag.name }));
	const franchises = useFranchisesInfinite(tagIDs.map(Number));
	const franchiseItems =
		franchises.data?.pages.flatMap((page) => page.items) ?? [];
	const session = useSession();
	const { capabilities } = useTVMode();
	const canManage =
		session.data?.is_admin === true && capabilities.canAccessAdmin;
	const { targetRef: tvRef, tvMode } =
		useTVFocusable<HTMLDivElement>("franchises-page");
	return (
		<Stack
			gap="lg"
			ref={embedded ? undefined : tvRef}
			tabIndex={!embedded && tvMode ? -1 : undefined}
			data-tv-page-root={embedded ? undefined : "true"}
			data-tv-focus-key={embedded ? undefined : "franchises-page"}
		>
			{embedded ? (
				<Group justify="space-between" align="flex-end" wrap="wrap">
					<MultiSelect
						placeholder={t("catalog.allGenres")}
						aria-label={t("catalog.tagFilter")}
						data={filterTags}
						value={tagIDs}
						onChange={setTagIDs}
						clearable
						searchable
						nothingFoundMessage={t("video.noTags")}
						w={{ base: "100%", sm: 320 }}
					/>
					{canManage && <CreateFranchiseButton />}
				</Group>
			) : (
				<Group justify="space-between">
					<Title order={1} size="h2">
						{t("catalog.franchises")}
					</Title>
					{canManage && <CreateFranchiseButton />}
				</Group>
			)}
			{!embedded && (
				<MultiSelect
					placeholder={t("catalog.allGenres")}
					aria-label={t("catalog.tagFilter")}
					data={filterTags}
					value={tagIDs}
					onChange={setTagIDs}
					clearable
					searchable
					nothingFoundMessage={t("video.noTags")}
					w={{ base: "100%", sm: 320 }}
				/>
			)}
			{franchises.isPending ? (
				<CardGridSkeletons textLines={1} />
			) : franchises.isError ? (
				<Alert color="red">
					{t("catalog.error")}
					<Button
						variant="light"
						size="xs"
						mt="xs"
						onClick={() => void franchises.refetch()}
					>
						{t("common.retry")}
					</Button>
				</Alert>
			) : franchiseItems.length === 0 ? (
				<EmptyState
					icon={Clapperboard}
					title={t("catalog.emptyFranchises")}
					description={t("common.emptyLibraryHint")}
					testID="franchises-empty"
				/>
			) : (
				<Stack gap="sm">
					<SimpleGrid cols={{ base: 2, sm: 3, md: 4, lg: 5 }} spacing="md">
						{franchiseItems.map((franchise) => (
							<FranchiseCard
								key={franchise.id}
								id={franchise.id}
								name={franchise.name}
								coverURL={franchise.cover_url}
								tags={franchise.tags ?? []}
							/>
						))}
					</SimpleGrid>
					{franchises.hasNextPage && (
						<Button
							variant="light"
							w="fit-content"
							loading={franchises.isFetchingNextPage}
							onClick={() => void franchises.fetchNextPage()}
						>
							{t("catalog.showMore")}
						</Button>
					)}
				</Stack>
			)}
		</Stack>
	);
}
