import {
	Alert,
	Button,
	Group,
	SegmentedControl,
	Stack,
	TextInput,
	Title,
} from "@mantine/core";
import { useDebouncedValue } from "@mantine/hooks";
import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { Disc3 } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useAudioList, useMedia } from "../../api/media";
import { useSession } from "../../api/session";
import { EmptyState } from "../../components/EmptyState";
import { CollectionsSection } from "../collections/CollectionsSection";
import { LEGACY_COLLECTIONS_ENABLED } from "../collections/legacy";
import { FavoriteArtistsSection } from "../favorites/FavoriteArtistsSection";
import { CardGridSkeletons } from "../media/CardGridSkeletons";
import { useAudioPlayer } from "../player/AudioPlayerProvider";
import { TVButton, TVFocusScope, useTVFocusable } from "../tv/tvFocus";
import { useTVMode } from "../tv/useTVMode";
import { UploadButton } from "../upload/UploadButton";
import { AudioTrackRow } from "./AudioTrackRow";
import { FavoriteAudioLink } from "./FavoriteAudioLink";

function AudioEmptyState({ searching }: { searching: boolean }) {
	const { t } = useTranslation();
	return (
		<EmptyState
			icon={Disc3}
			title={t("audio.empty")}
			description={
				searching ? t("common.emptySearchHint") : t("common.emptyLibraryHint")
			}
			testID="audio-empty"
		/>
	);
}

export function AudioPage() {
	const { t } = useTranslation();
	const player = useAudioPlayer();
	const [query, setQuery] = useState("");
	const [sort, setSort] = useState<"desc" | "asc">("desc");
	const [debounced] = useDebouncedValue(query.trim(), 300);
	// ТВ-режим: корень — spatial-секция, строки внутри — цели навигации.
	const { targetRef: tvRef, tvMode } =
		useTVFocusable<HTMLDivElement>("audio-page");
	const { targetRef: searchRef } = useTVFocusable<HTMLInputElement>(
		"audio-search",
		undefined,
		undefined,
		{ secondary: true },
	);
	const { targetRef: sortRef } = useTVFocusable<HTMLDivElement>(
		"audio-sort",
		() => setSort((prev) => (prev === "asc" ? "desc" : "asc")),
		undefined,
		{ secondary: true },
	);

	const { play: playID = null } = useSearch({ from: "/audio/" });
	const navigate = useNavigate();
	// Фиксируем id один раз: дальше URL очищается, а запрос уже запущен.
	const [requestedID] = useState<number | null>(playID);
	const requested = useMedia(requestedID ?? 0, requestedID !== null);
	const playedRef = useRef<number | null>(null);
	// Клик по другому треку во время загрузки ?play отменяет автозапуск.
	const interactedRef = useRef(false);
	const list = useAudioList(debounced, undefined, true, sort);
	const items = list.data?.pages.flatMap((page) => page.items) ?? [];
	const { data: session } = useSession();
	const isAdmin = session?.is_admin === true;
	const { capabilities } = useTVMode();

	// ?play=<id> — переход со страницы видео «Открыть трек».
	// Параметр одноразовый: сразу убираем его из URL, иначе F5 и «назад»
	// повторяли бы автозапуск.
	const clearedRef = useRef(false);
	useEffect(() => {
		if (playID === null || clearedRef.current) {
			return;
		}
		clearedRef.current = true;
		interactedRef.current = false;
		void navigate({ to: "/audio", search: {}, replace: true });
	}, [playID, navigate]);

	useEffect(() => {
		const track = requested.data;
		if (track === undefined || requestedID === null) {
			return;
		}
		if (playedRef.current === requestedID) {
			return;
		}
		playedRef.current = requestedID;
		if (interactedRef.current) {
			return;
		}
		// Тот же трек на паузе — просто продолжаем, а не перезапускаем.
		if (player.current?.id === track.id) {
			if (!player.playing) {
				player.toggle();
			}
			return;
		}
		player.playQueue([track], 0);
	}, [requestedID, requested.data, player]);

	return (
		<Stack
			gap="lg"
			onPointerDownCapture={() => {
				interactedRef.current = true;
			}}
			onKeyDownCapture={() => {
				// ТВ и клавиатура: Enter по строке тоже отменяет поздний ?play.
				interactedRef.current = true;
			}}
			ref={tvRef}
			tabIndex={tvMode ? -1 : undefined}
			data-tv-page-root="true"
			data-tv-focus-key="audio-page"
		>
			<Group justify="space-between" align="center" wrap="wrap">
				<Title order={1} size="h2">
					{t("audio.title")}
				</Title>
				<Group gap="xs">
					<Button component={Link} to="/artists" variant="light">
						{t("artists.title")}
					</Button>
					<UploadButton type="audio" />
				</Group>
			</Group>
			<TVFocusScope focusKey="audio-page">
				<FavoriteAudioLink />
			</TVFocusScope>
			<Group gap="sm" wrap="wrap">
				<TextInput
					ref={searchRef}
					placeholder={t("audio.search")}
					aria-label={t("audio.search")}
					value={query}
					onChange={(event) => {
						setQuery(event.currentTarget.value);
					}}
					w={{ base: "100%", sm: 320 }}
				/>
				<div ref={sortRef} tabIndex={tvMode ? -1 : undefined}>
					<SegmentedControl
						size="xs"
						value={sort}
						onChange={(value) => setSort(value === "asc" ? "asc" : "desc")}
						data={[
							{ value: "desc", label: t("common.newest") },
							{ value: "asc", label: t("common.oldest") },
						]}
					/>
				</div>
			</Group>
			{/* При поиске секции не нужны: они не фильтруются.
			Блока продолжения здесь нет: недослушанный трек поднимается
			мини-плеером на паузе сразу после загрузки. */}
			{debounced === "" && (
				<FavoriteArtistsSection onSelect={(name) => setQuery(name)} />
			)}
			{LEGACY_COLLECTIONS_ENABLED && debounced === "" && (
				<CollectionsSection type="audio" />
			)}
			{list.isPending ? (
				<CardGridSkeletons textLines={2} />
			) : list.isError && items.length === 0 ? (
				<Alert color="red" variant="light" title={t("audio.error")}>
					<Button
						variant="light"
						size="xs"
						mt="xs"
						onClick={() => {
							void list.refetch();
						}}
					>
						{t("common.retry")}
					</Button>
				</Alert>
			) : items.length === 0 ? (
				<AudioEmptyState searching={debounced !== ""} />
			) : (
				<TVFocusScope focusKey="audio-page">
					{debounced === "" && (
						<Title order={2} size="h4">
							{t("audio.all")}
						</Title>
					)}
					<Stack gap="xs">
						{items.map((media, index) => (
							<AudioTrackRow
								key={media.id}
								media={media}
								onPlay={() => {
									if (player.current?.id === media.id) {
										player.toggle();
										return;
									}
									// Клик по строке запускает мини-плеер; полный
									// плеер открывается кликом по названию в нём.
									player.playQueue(items, index);
								}}
								showDelete={isAdmin && capabilities.canDelete}
								isCurrent={player.current?.id === media.id}
							/>
						))}
					</Stack>
					{list.isFetchNextPageError ? (
						<Alert color="red" variant="light" title={t("audio.error")}>
							<Button
								variant="light"
								size="xs"
								mt="xs"
								onClick={() => {
									void list.fetchNextPage();
								}}
							>
								{t("common.retry")}
							</Button>
						</Alert>
					) : (
						list.hasNextPage && (
							<TVButton
								focusKey="audio-load-more"
								variant="light"
								w="fit-content"
								loading={list.isFetchingNextPage}
								onClick={() => {
									void list.fetchNextPage();
								}}
							>
								{t("audio.loadMore")}
							</TVButton>
						)
					)}
				</TVFocusScope>
			)}
		</Stack>
	);
}
