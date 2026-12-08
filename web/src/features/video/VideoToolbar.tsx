import {
	Badge,
	Button,
	CloseButton,
	Group,
	MultiSelect,
	SegmentedControl,
	Select,
	TextInput,
} from "@mantine/core";
import { CheckSquare } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useTVFocusable } from "../tv/tvFocus";

export type TagOption = { value: string; label: string };

export type VideoToolbarProps = {
	query: string;
	onQueryChange: (value: string) => void;
	sort: "desc" | "asc";
	onSortChange: (value: "desc" | "asc") => void;
	selectedFormat: string | null;
	onSelectedFormatChange: (value: string | null) => void;
	selectedTags: string[];
	onSelectedTagsChange: (value: string[]) => void;
	formatTags: TagOption[];
	filterTags: TagOption[];
	canBulkTag: boolean;
	bulkActive: boolean;
	onToggleBulk: () => void;
};

export function VideoToolbar({
	query,
	onQueryChange,
	sort,
	onSortChange,
	selectedFormat,
	onSelectedFormatChange,
	selectedTags,
	onSelectedTagsChange,
	formatTags,
	filterTags,
	canBulkTag,
	bulkActive,
	onToggleBulk,
}: VideoToolbarProps) {
	const { t } = useTranslation();
	const clearLabel = t("video.clearFilters");
	const { targetRef: searchRef } = useTVFocusable<HTMLInputElement>(
		"video-search",
		undefined,
		undefined,
		{ secondary: true },
	);
	const { targetRef: sortRef, tvMode } = useTVFocusable<HTMLDivElement>(
		"video-sort",
		() => onSortChange(sort === "asc" ? "desc" : "asc"),
		undefined,
		{ secondary: true },
	);
	return (
		<>
			<Group gap="sm" wrap="wrap" align="center">
				<TextInput
					ref={searchRef}
					placeholder={t("video.search")}
					aria-label={t("video.search")}
					value={query}
					onChange={(event) => {
						onQueryChange(event.currentTarget.value);
					}}
					w={{ base: "100%", sm: 300 }}
				/>
				<Select
					placeholder={t("video.allFormats")}
					aria-label={t("video.formatFilter")}
					data={formatTags}
					value={selectedFormat}
					onChange={onSelectedFormatChange}
					clearable
					nothingFoundMessage={t("video.noFormatTags")}
					w={{ base: "100%", sm: 170 }}
				/>
				<MultiSelect
					placeholder={t("video.allTags")}
					aria-label={t("video.tagsFilter")}
					data={filterTags}
					value={selectedTags}
					onChange={onSelectedTagsChange}
					clearable
					searchable
					nothingFoundMessage={t("video.noTags")}
					w={{ base: "100%", sm: 220 }}
				/>
				<div ref={sortRef} tabIndex={tvMode ? -1 : undefined}>
					<SegmentedControl
						size="xs"
						value={sort}
						onChange={(value) => onSortChange(value === "asc" ? "asc" : "desc")}
						data={[
							{ value: "desc", label: t("common.newest") },
							{ value: "asc", label: t("common.oldest") },
						]}
					/>
				</div>
				{canBulkTag && (
					<Button
						variant={bulkActive ? "filled" : "light"}
						size="compact-sm"
						leftSection={<CheckSquare size={16} />}
						onClick={onToggleBulk}
					>
						{bulkActive ? t("tags.bulkExit") : t("tags.bulkStart")}
					</Button>
				)}
			</Group>
			{(selectedFormat !== null || selectedTags.length > 0) && (
				<Group gap="xs">
					{selectedFormat !== null && (
						<Badge
							variant="light"
							rightSection={
								<CloseButton
									size="xs"
									aria-label={clearLabel}
									onClick={() => onSelectedFormatChange(null)}
								/>
							}
						>
							{formatTags.find((tag) => tag.value === selectedFormat)?.label}
						</Badge>
					)}
					{selectedTags.map((value) => (
						<Badge
							key={value}
							variant="light"
							rightSection={
								<CloseButton
									size="xs"
									aria-label={clearLabel}
									onClick={() =>
										onSelectedTagsChange(
											selectedTags.filter((item) => item !== value),
										)
									}
								/>
							}
						>
							{filterTags.find((tag) => tag.value === value)?.label}
						</Badge>
					))}
					<Button
						variant="subtle"
						size="compact-xs"
						onClick={() => {
							onSelectedFormatChange(null);
							onSelectedTagsChange([]);
						}}
					>
						{clearLabel}
					</Button>
				</Group>
			)}
		</>
	);
}
