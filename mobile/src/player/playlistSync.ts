import {
	type AudioQueueState,
	getApiConfig,
	type Media,
	signStreams,
} from "@flux/shared";
import type { AudioPlaylist, AudioPlaylistLoopMode } from "expo-audio";

export interface AudioWindowEntry {
	readonly queueIndex: number;
	readonly media: Media;
	readonly uri: string;
	readonly isLocal: boolean;
	/** Unix seconds для signed URL; null у локального файла. */
	readonly expiresAt: number | null;
}

export interface SignedSource {
	readonly url: string;
	readonly expiresAt: number;
}

export interface ApplyWindowResult {
	readonly entries: AudioWindowEntry[];
	readonly pendingSeek: {
		readonly mediaId: number;
		readonly position: number;
		readonly play: boolean;
	} | null;
	readonly rebuilt: boolean;
}

export const RENEW_MARGIN_SECONDS = 10 * 60;
const API_SUFFIX = /\/api\/?$/i;
const HTTP_URL_START = /^https?:\/\//i;

// Ближайший момент, когда не-текущая подпись окна войдёт в запас
// RENEW_MARGIN_SECONDS и её надо переподписать. Текущий трек не трогаем:
// смена его URL пересобрала бы нативный плейлист и оборвала воспроизведение.
export function nextWindowRenewalMs(
	entries: readonly AudioWindowEntry[],
	currentMediaId: number | null,
	nowMs: number = Date.now(),
): number | null {
	const now = Math.floor(nowMs / 1000);
	let soonestMs: number | null = null;
	for (const entry of entries) {
		if (entry.expiresAt === null) {
			continue;
		}
		if (entry.media.id === currentMediaId) {
			continue;
		}
		const remainingMs = (entry.expiresAt - RENEW_MARGIN_SECONDS - now) * 1000;
		if (soonestMs === null || remainingMs < soonestMs) {
			soonestMs = remainingMs;
		}
	}
	if (soonestMs === null) {
		return null;
	}
	return Math.max(soonestMs, 1000);
}

export function absoluteStreamUrl(raw: string): string {
	if (HTTP_URL_START.test(raw)) {
		return raw;
	}
	const origin = getApiConfig().baseUrl.replace(API_SUFFIX, "");
	return raw.startsWith("/") ? `${origin}${raw}` : `${origin}/${raw}`;
}

function sameSource(left: AudioWindowEntry, right: AudioWindowEntry): boolean {
	return (
		left.media.id === right.media.id &&
		left.uri === right.uri &&
		left.queueIndex === right.queueIndex
	);
}

function sameEntryForDiff(
	left: AudioWindowEntry,
	right: AudioWindowEntry,
): boolean {
	return left.media.id === right.media.id && left.uri === right.uri;
}

export interface PendingSeekState {
	readonly mediaId: number;
	readonly position: number;
	readonly play: boolean;
}

// Инкрементальный синк (shuffle/repeat/AppState) не должен затирать ещё не
// выполненный seek текущего трека; новый pendingSeek из rebuild важнее.
export function pendingSeekAfterSync(options: {
	readonly previous: PendingSeekState | null;
	readonly applied: PendingSeekState | null;
	readonly rebuilt: boolean;
	readonly targetMediaId: number | null;
}): PendingSeekState | null {
	if (options.applied !== null) {
		return options.applied;
	}
	if (
		options.previous !== null &&
		!options.rebuilt &&
		options.previous.mediaId === options.targetMediaId
	) {
		return options.previous;
	}
	return null;
}

export function shouldPauseAfterApply(
	appliedPendingSeek: PendingSeekState | null,
	playAfter: boolean | undefined,
): boolean {
	return appliedPendingSeek === null && playAfter === false;
}

export interface ResolveWindowResult {
	readonly entries: AudioWindowEntry[];
	/** Индекс текущего элемента в entries; -1, если current не разрешён. */
	readonly currentSlot: number;
}

// Собирает источники окна: offline-файл важнее сети; для удалённых треков
// переиспользует действующую подпись/URL из кэша, а недостающие подписывает
// одним батч-запросом через обычный apiFetch (single-flight refresh в JS).
// Отсутствующая подпись не-текущего элемента (трек удалён из библиотеки, а в
// очереди остался старый снимок) не блокирует остальное окно: элемент
// пропускается. Отсутствие подписи текущего элемента — ошибка: бросаем.
export async function resolveWindowEntries(options: {
	readonly state: AudioQueueState;
	readonly planIndices: readonly number[];
	readonly currentSlot: number;
	readonly existing: readonly AudioWindowEntry[];
	readonly signedCache: Map<number, SignedSource>;
	readonly getDownloadedPath: (mediaId: number) => string | null;
	/** Recovery/ручной retry: не переиспользовать старые подписи и кэш. */
	readonly forceSign?: boolean;
}): Promise<ResolveWindowResult> {
	const now = Math.floor(Date.now() / 1000);
	const existingByMedia = new Map<number, AudioWindowEntry>();
	for (const entry of options.existing) {
		existingByMedia.set(entry.media.id, entry);
	}
	const resolved: (AudioWindowEntry | null)[] = options.planIndices.map(
		() => null,
	);
	const pending: {
		slot: number;
		queueIndex: number;
		media: Media;
		isCurrent: boolean;
	}[] = [];
	for (let slot = 0; slot < options.planIndices.length; slot += 1) {
		const queueIndex = options.planIndices[slot];
		if (queueIndex === undefined) {
			continue;
		}
		const media = options.state.items[queueIndex];
		if (media === undefined) {
			continue;
		}
		const localPath = options.getDownloadedPath(media.id);
		if (localPath !== null) {
			resolved[slot] = {
				queueIndex,
				media,
				uri: localPath,
				isLocal: true,
				expiresAt: null,
			};
			continue;
		}
		const existing = existingByMedia.get(media.id);
		const cached =
			options.forceSign === true
				? undefined
				: options.signedCache.get(media.id);
		const candidate =
			cached ??
			(options.forceSign !== true &&
			existing !== undefined &&
			!existing.isLocal &&
			existing.expiresAt !== null
				? { url: existing.uri, expiresAt: existing.expiresAt }
				: null);
		const isCurrent = slot === options.currentSlot;
		const margin = isCurrent ? 0 : RENEW_MARGIN_SECONDS;
		if (candidate !== null && candidate.expiresAt - now > margin) {
			options.signedCache.set(media.id, candidate);
			resolved[slot] = {
				queueIndex,
				media,
				uri: candidate.url,
				isLocal: false,
				expiresAt: candidate.expiresAt,
			};
			continue;
		}
		pending.push({ slot, queueIndex, media, isCurrent });
	}
	if (pending.length > 0) {
		const ids = [...new Set(pending.map((target) => target.media.id))];
		const signed = await signStreams(ids);
		for (const target of pending) {
			const source = signed[target.media.id];
			if (source === undefined) {
				if (target.isCurrent) {
					throw new Error(`stream sign failed for media ${target.media.id}`);
				}
				// Устаревший не-текущий элемент пропускаем, окно не блокируем.
				continue;
			}
			const next: SignedSource = {
				url: absoluteStreamUrl(source.url),
				expiresAt: source.expiresAt,
			};
			options.signedCache.set(target.media.id, next);
			resolved[target.slot] = {
				queueIndex: target.queueIndex,
				media: target.media,
				uri: next.url,
				isLocal: false,
				expiresAt: next.expiresAt,
			};
		}
	}
	const entries: AudioWindowEntry[] = [];
	let currentSlot = -1;
	for (let slot = 0; slot < resolved.length; slot += 1) {
		const entry = resolved[slot];
		if (entry === null || entry === undefined) {
			continue;
		}
		if (slot === options.currentSlot) {
			currentSlot = entries.length;
		}
		entries.push(entry);
	}
	return { entries, currentSlot };
}

function toSource(entry: AudioWindowEntry): { uri: string } {
	return { uri: entry.uri };
}

function rebuildWindow(options: {
	playlist: AudioPlaylist;
	target: AudioWindowEntry[];
	currentSlot: number;
	loopMode: AudioPlaylistLoopMode;
	desiredPlaying: boolean;
	seekPosition?: number;
}): ApplyWindowResult {
	const { playlist, target, currentSlot, desiredPlaying } = options;
	const current = target[currentSlot];
	const pendingSeek =
		current !== undefined &&
		options.seekPosition !== undefined &&
		options.seekPosition > 0
			? {
					mediaId: current.media.id,
					position: options.seekPosition,
					play: desiredPlaying,
				}
			: null;
	playlist.pause();
	playlist.clear();
	for (const entry of target) {
		playlist.add(toSource(entry));
	}
	playlist.loop = options.loopMode;
	if (currentSlot > 0) {
		playlist.skipTo(currentSlot);
	}
	if (pendingSeek === null && desiredPlaying) {
		playlist.play();
	}
	return { entries: target, pendingSeek, rebuilt: true };
}

function targetPrefixMatches(
	existingBefore: readonly AudioWindowEntry[],
	targetBefore: readonly AudioWindowEntry[],
): boolean {
	if (targetBefore.length > existingBefore.length) {
		return false;
	}
	const offset = existingBefore.length - targetBefore.length;
	return targetBefore.every((entry, index) => {
		const old = existingBefore[offset + index];
		return old !== undefined && sameEntryForDiff(old, entry);
	});
}

function incrementalWindow(options: {
	playlist: AudioPlaylist;
	existing: readonly AudioWindowEntry[];
	target: AudioWindowEntry[];
	playingSlot: number;
	targetIndex: number;
	loopMode: AudioPlaylistLoopMode;
	desiredPlaying: boolean;
	isIOS?: boolean;
	currentTime?: number;
}): ApplyWindowResult {
	const { playlist, target, targetIndex, loopMode, desiredPlaying } = options;
	const entries = [...options.existing];
	const existingBefore = entries.slice(0, options.playingSlot);
	const targetBefore = target.slice(0, targetIndex);
	const removeLead = existingBefore.length - targetBefore.length;
	if (options.isIOS === true && removeLead > 0) {
		// iOS: remove(at:) элемента до текущего пересобирает AVQueuePlayer
		// и перезапускает трек с нуля. Полная пересборка окна с pendingSeek
		// на текущую позицию сохраняет место без рестарта с начала.
		return rebuildWindow({
			playlist,
			target,
			currentSlot: targetIndex,
			loopMode,
			desiredPlaying,
			...(options.currentTime === undefined
				? {}
				: { seekPosition: options.currentTime }),
		});
	}
	for (let i = 0; i < removeLead; i += 1) {
		playlist.remove(0);
		entries.shift();
	}
	const existingAfter = entries.slice(targetIndex + 1);
	const targetAfter = target.slice(targetIndex + 1);
	let common = 0;
	while (common < existingAfter.length && common < targetAfter.length) {
		const left = existingAfter[common];
		const right = targetAfter[common];
		if (
			left === undefined ||
			right === undefined ||
			!sameEntryForDiff(left, right)
		) {
			break;
		}
		common += 1;
	}
	for (
		let index = entries.length - 1;
		index > targetIndex + common;
		index -= 1
	) {
		playlist.remove(index);
		entries.pop();
	}
	for (const entry of targetAfter.slice(common)) {
		playlist.add(toSource(entry));
		entries.push(entry);
	}
	playlist.loop = loopMode;
	if (desiredPlaying && !playlist.playing) {
		playlist.play();
	}
	return { entries: target, pendingSeek: null, rebuilt: false };
}

function needsRebuild(
	playlist: AudioPlaylist,
	existing: readonly AudioWindowEntry[],
	targetCurrent: AudioWindowEntry,
): number | null {
	if (existing.length === 0 || playlist.trackCount !== existing.length) {
		return null;
	}
	const playingSlot = playlist.currentIndex;
	const playing = existing[playingSlot];
	if (
		playing === undefined ||
		playing.media.id !== targetCurrent.media.id ||
		playing.uri !== targetCurrent.uri
	) {
		return null;
	}
	const targetIndex = existing.findIndex((entry) =>
		sameSource(entry, targetCurrent),
	);
	const targetByUri =
		targetIndex >= 0
			? targetIndex
			: existing.findIndex((entry) => sameEntryForDiff(entry, targetCurrent));
	return targetByUri >= 0 ? playingSlot : null;
}

// Применяет новое окно к нативному плейлисту: естественный переход и
// обновление хвоста идут инкрементально; смена текущего/ошибка/
// структурная правка — полной пересборкой. На Android инкрементальная
// обрезка головы позицию не сбрасывает; на iOS remove до текущего
// пересобирает AVQueuePlayer, поэтому там при обрезке головы идём в
// полную пересборку с pendingSeek на текущую позицию.
export function applyAudioWindow(options: {
	readonly playlist: AudioPlaylist;
	readonly existing: readonly AudioWindowEntry[];
	readonly target: AudioWindowEntry[];
	readonly currentSlot: number;
	readonly loopMode: AudioPlaylistLoopMode;
	readonly desiredPlaying: boolean;
	readonly forceReload?: boolean;
	readonly seekPosition?: number;
	readonly isIOS?: boolean;
	readonly currentTime?: number;
}): ApplyWindowResult {
	const { playlist, existing, target, currentSlot, loopMode, desiredPlaying } =
		options;
	if (target.length === 0) {
		playlist.pause();
		playlist.clear();
		return { entries: [], pendingSeek: null, rebuilt: true };
	}
	const targetCurrent = target[currentSlot];
	if (targetCurrent === undefined) {
		return { entries: [], pendingSeek: null, rebuilt: true };
	}
	const playingSlot =
		options.forceReload === true
			? null
			: needsRebuild(playlist, existing, targetCurrent);
	const targetIndex =
		playingSlot === null
			? -1
			: (() => {
					const exact = target.findIndex((entry) =>
						sameSource(entry, targetCurrent),
					);
					return exact >= 0
						? exact
						: target.findIndex((entry) =>
								sameEntryForDiff(entry, targetCurrent),
							);
				})();
	const canIncremental =
		playingSlot !== null &&
		targetIndex >= 0 &&
		targetPrefixMatches(
			existing.slice(0, playingSlot),
			target.slice(0, targetIndex),
		);
	if (!canIncremental) {
		return rebuildWindow({
			playlist,
			target,
			currentSlot,
			loopMode,
			desiredPlaying,
			...(options.seekPosition === undefined
				? {}
				: { seekPosition: options.seekPosition }),
		});
	}
	return incrementalWindow({
		playlist,
		existing,
		target,
		playingSlot,
		targetIndex,
		loopMode,
		desiredPlaying,
		isIOS: options.isIOS === true,
		...(options.currentTime === undefined
			? {}
			: { currentTime: options.currentTime }),
	});
}
