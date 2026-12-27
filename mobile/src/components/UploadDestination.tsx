import Ionicons from "@expo/vector-icons/Ionicons";
import { useState } from "react";
import {
	ActivityIndicator,
	FlatList,
	Pressable,
	StyleSheet,
	Text,
	View,
} from "react-native";
import {
	useFranchisesInfinite,
	useWork,
	useWorksInfinite,
} from "../api/catalog";
import { t, useLanguage } from "../i18n";
import { useTheme } from "../theme/ThemeProvider";
import type {
	UploadDestinationKind,
	UploadDestinationValue,
} from "../upload/types";

type Picker = "work" | "season" | "franchise" | null;

// Куда добавить загруженное видео: сольное, в сериал (сезон), в серию
// фильмов или во франшизу. Список сезонов подтягивается по выбранному
// произведению.
export function UploadDestination({
	value,
	onChange,
}: {
	value: UploadDestinationValue;
	onChange: (next: UploadDestinationValue) => void;
}) {
	useLanguage();
	const { colors, spacing } = useTheme();
	const [picker, setPicker] = useState<Picker>(null);
	const series = useWorksInfinite("series");
	const filmSeries = useWorksInfinite("film_series");
	const franchises = useFranchisesInfinite();
	const work = useWork(value.workID ?? 0, value.workID !== null);
	const labels = {
		standalone: t("upload.destination.standalone"),
		series: t("upload.destination.series"),
		film_series: t("upload.destination.filmSeries"),
		franchise: t("upload.destination.franchise"),
		season: t("upload.destination.season"),
	};

	const activeWorksQuery = value.kind === "series" ? series : filmSeries;
	const works =
		activeWorksQuery.data?.pages.flatMap((page) => page.items) ?? [];
	const franchiseItems =
		franchises.data?.pages.flatMap((page) => page.items) ?? [];
	const selectedWork = works.find((item) => item.id === value.workID);
	const season = (work.data?.seasons ?? []).find(
		(item) => item.id === value.seasonID,
	);

	const chooseKind = (kind: UploadDestinationKind) => {
		onChange({
			kind,
			workID: null,
			seasonID: null,
			franchiseID: null,
		});
	};

	const pickerTitle =
		picker === "work"
			? value.kind === "series"
				? labels.series
				: labels.film_series
			: picker === "season"
				? labels.season
				: labels.franchise;

	const rows =
		picker === "work"
			? works.map((item) => ({
					id: item.id,
					label: item.title,
				}))
			: picker === "season"
				? (work.data?.seasons ?? []).map((item) => ({
						id: item.id,
						label:
							item.title ||
							`${t("upload.destination.season")} ${item.season_number}`,
					}))
				: franchiseItems.map((item) => ({
						id: item.id,
						label: item.name,
					}));
	const pickerHasNextPage =
		picker === "work"
			? activeWorksQuery.hasNextPage
			: picker === "franchise"
				? franchises.hasNextPage
				: false;
	const pickerFetchingNextPage =
		picker === "work"
			? activeWorksQuery.isFetchingNextPage
			: picker === "franchise"
				? franchises.isFetchingNextPage
				: false;
	const loadMore = () => {
		if (picker === "work") {
			if (
				activeWorksQuery.hasNextPage &&
				!activeWorksQuery.isFetchingNextPage
			) {
				void activeWorksQuery.fetchNextPage();
			}
		} else if (picker === "franchise") {
			if (franchises.hasNextPage && !franchises.isFetchingNextPage) {
				void franchises.fetchNextPage();
			}
		}
	};

	return (
		<View style={{ gap: spacing.sm }}>
			<Text style={{ color: colors.textMuted }}>
				{t("upload.destination.title")}
			</Text>
			<KindChips value={value.kind} onChange={chooseKind} labels={labels} />
			<TargetFields
				value={value}
				labels={labels}
				workTitle={selectedWork?.title}
				season={season}
				franchiseName={
					franchiseItems.find((item) => item.id === value.franchiseID)?.name
				}
				onOpen={setPicker}
			/>
			{picker !== null && (
				<DestinationPicker
					title={pickerTitle}
					rows={rows}
					hasNextPage={pickerHasNextPage}
					isFetchingNextPage={pickerFetchingNextPage}
					onLoadMore={loadMore}
					onPick={(id) => {
						if (picker === "work") {
							onChange({ ...value, workID: id, seasonID: null });
						} else if (picker === "season") {
							onChange({ ...value, seasonID: id });
						} else {
							onChange({ ...value, franchiseID: id });
						}
						setPicker(null);
					}}
					onClose={() => setPicker(null)}
				/>
			)}
		</View>
	);
}

function TargetFields({
	value,
	labels,
	workTitle,
	season,
	franchiseName,
	onOpen,
}: {
	value: UploadDestinationValue;
	labels: { season: string };
	workTitle: string | undefined;
	season: { id: number; title: string; season_number: number } | undefined;
	franchiseName: string | undefined;
	onOpen: (picker: Picker) => void;
}) {
	const { colors, radii } = useTheme();
	const isWorkKind = value.kind === "series" || value.kind === "film_series";
	const seasonLabel =
		season?.title !== undefined && season.title !== ""
			? season.title
			: `${labels.season} ${season?.season_number ?? ""}`;
	return (
		<>
			{isWorkKind && (
				<Pressable
					accessibilityRole="button"
					testID="upload-destination-work"
					onPress={() => onOpen("work")}
					style={[
						styles.field,
						{ borderColor: colors.border, borderRadius: radii.md },
					]}
				>
					<Text style={{ color: workTitle ? colors.text : colors.textMuted }}>
						{workTitle ?? t("upload.destination.pickWork")}
					</Text>
					<Ionicons name="chevron-down" size={16} color={colors.textMuted} />
				</Pressable>
			)}
			{value.kind === "series" && value.workID !== null && (
				<Pressable
					accessibilityRole="button"
					testID="upload-destination-season"
					onPress={() => onOpen("season")}
					style={[
						styles.field,
						{ borderColor: colors.border, borderRadius: radii.md },
					]}
				>
					<Text style={{ color: season ? colors.text : colors.textMuted }}>
						{season ? seasonLabel : t("upload.destination.pickSeason")}
					</Text>
					<Ionicons name="chevron-down" size={16} color={colors.textMuted} />
				</Pressable>
			)}
			{value.kind === "franchise" && (
				<Pressable
					accessibilityRole="button"
					testID="upload-destination-franchise"
					onPress={() => onOpen("franchise")}
					style={[
						styles.field,
						{ borderColor: colors.border, borderRadius: radii.md },
					]}
				>
					<Text style={{ color: colors.text }}>
						{franchiseName ?? t("upload.destination.pickFranchise")}
					</Text>
					<Ionicons name="chevron-down" size={16} color={colors.textMuted} />
				</Pressable>
			)}
		</>
	);
}

function KindChips({
	value,
	onChange,
	labels,
}: {
	value: UploadDestinationKind;
	onChange: (kind: UploadDestinationKind) => void;
	labels: Record<UploadDestinationKind, string>;
}) {
	const { colors, radii } = useTheme();
	const kinds: UploadDestinationKind[] = [
		"standalone",
		"series",
		"film_series",
		"franchise",
	];
	return (
		<View style={[styles.wrap, { gap: 6 }]}>
			{kinds.map((kind) => {
				const active = value === kind;
				return (
					<Pressable
						accessibilityRole="button"
						key={kind}
						testID={`upload-destination-${kind}`}
						onPress={() => onChange(kind)}
						style={[
							styles.chip,
							{
								borderRadius: radii.md,
								borderColor: active ? colors.accent : colors.border,
								backgroundColor: active ? colors.surfaceMuted : colors.surface,
							},
						]}
					>
						<Text style={{ color: active ? colors.accent : colors.text }}>
							{labels[kind]}
						</Text>
					</Pressable>
				);
			})}
		</View>
	);
}

function DestinationPicker({
	title,
	rows,
	hasNextPage,
	isFetchingNextPage,
	onLoadMore,
	onPick,
	onClose,
}: {
	title: string;
	rows: { id: number; label: string }[];
	hasNextPage: boolean;
	isFetchingNextPage: boolean;
	onLoadMore: () => void;
	onPick: (id: number) => void;
	onClose: () => void;
}) {
	const { colors } = useTheme();
	return (
		<View
			style={[
				styles.list,
				{ borderColor: colors.border, backgroundColor: colors.surface },
			]}
		>
			<View style={[styles.row, styles.between]}>
				<Text style={{ color: colors.text, fontWeight: "600" }}>{title}</Text>
				<Pressable
					accessibilityRole="button"
					onPress={onClose}
					testID="upload-picker-close"
				>
					<Ionicons name="close" size={18} color={colors.textMuted} />
				</Pressable>
			</View>
			<FlatList
				data={rows}
				keyExtractor={(row) => String(row.id)}
				style={{ maxHeight: 220 }}
				contentContainerStyle={rows.length === 0 ? { padding: 8 } : undefined}
				ListEmptyComponent={
					<Text style={{ color: colors.textMuted }}>
						{t("search.noResults")}
					</Text>
				}
				onEndReached={() => {
					if (hasNextPage && !isFetchingNextPage) {
						onLoadMore();
					}
				}}
				onEndReachedThreshold={0.4}
				ListFooterComponent={
					isFetchingNextPage ? (
						<ActivityIndicator color={colors.accent} style={{ padding: 8 }} />
					) : undefined
				}
				renderItem={({ item: row }) => (
					<Pressable
						accessibilityRole="button"
						testID={`upload-pick-${row.id}`}
						onPress={() => onPick(row.id)}
						style={styles.row}
					>
						<Text style={{ color: colors.text }}>{row.label}</Text>
					</Pressable>
				)}
			/>
		</View>
	);
}

const styles = StyleSheet.create({
	wrap: { flexDirection: "row", flexWrap: "wrap" },
	chip: { borderWidth: 1, paddingHorizontal: 10, paddingVertical: 6 },
	field: {
		flexDirection: "row",
		alignItems: "center",
		justifyContent: "space-between",
		borderWidth: 1,
		paddingHorizontal: 10,
		paddingVertical: 10,
	},
	list: { borderWidth: 1, borderRadius: 10, padding: 8, gap: 4 },
	row: { flexDirection: "row", paddingVertical: 8 },
	between: { justifyContent: "space-between", alignItems: "center" },
});
