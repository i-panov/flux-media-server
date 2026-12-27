export * from "./api/admin";
export {
	type AuthUser,
	approveDeviceCode,
	createDeviceCode,
	type DeviceCodeResponse,
	type DeviceInfoInput,
	type DeviceInspectResponse,
	type DevicePollResponse,
	type DeviceSession,
	fetchDevices,
	fetchMe,
	inspectDeviceCode,
	logout,
	pollDeviceCode,
	type RequestCodeResponse,
	renameDevice,
	requestCode,
	revokeDevice,
	type VerifyCodeResponse,
	verifyCode,
} from "./api/auth";
export * from "./api/catalog";
export {
	ApiError,
	apiFetch,
	apiFetchBlob,
	apiFetchText,
	getHealth,
	type HealthResponse,
} from "./api/client";
export * from "./api/clip";
export {
	addToCollection,
	type BulkMoveCollectionItemsInput,
	type BulkResult,
	bulkAddCollectionItems,
	bulkMoveCollectionItems,
	bulkRemoveCollectionItems,
	bulkResultSchema,
	type Collection,
	type CollectionItem,
	type CollectionStats,
	collectionItemSchema,
	collectionSchema,
	collectionStatsSchema,
	createCollection,
	deleteCollection,
	fetchAllCollections,
	fetchCollection,
	fetchCollectionItems,
	fetchCollectionItemsPage,
	fetchCollectionStats,
	fetchCollections,
	fetchCollectionsPage,
	moveCollection,
	moveCollectionItem,
	removeFromCollection,
	renameCollection,
} from "./api/collections";
export * from "./api/cover";
export * from "./api/extract";
export {
	type Favorite,
	favoriteSchema,
	favoritesListSchema,
	fetchFavoriteArtistIds,
	fetchFavoriteMedia,
	isStaleFavoriteError,
	toggleArtistFavorite,
	toggleFavorite,
} from "./api/favorites";
export { type HealthSnapshot, useHealthQuery } from "./api/health";
export * from "./api/import";
export {
	fetchLyrics,
	type Lyrics,
	lyricsSchema,
	type SaveLyricsInput,
	saveLyrics,
} from "./api/lyrics";
export * from "./api/mediaLoader";
export * from "./api/metadata";
export * from "./api/pagination";
export {
	type ContinueEntry,
	deleteProgress,
	fetchContinueWatching,
	fetchLatestUnfinishedAudio,
	fetchProgress,
	isUnfinishedProgress,
	type Progress,
	type ProgressEntry,
	progressEntrySchema,
	progressListSchema,
	progressSchema,
	type SaveProgressInput,
	saveProgress,
} from "./api/progress";
export * from "./api/streamSign";
export * from "./api/tags";
export type { CredentialsMode } from "./api/transport";
export {
	ACCESS_TOKEN_KEY,
	type ApiConfig,
	type AuthTransport,
	configureApi,
	createTokenTransport,
	createWebTransport,
	getApiConfig,
	REFRESH_TOKEN_KEY,
	RefreshError,
	resetApiConfig,
} from "./api/transport";
export * from "./api/trash";
export * from "./api/upload";
export * from "./api/uploadPoll";
export * from "./core/audioQueue";
export * from "./core/downloads";
export * from "./core/format";
export * from "./core/lyricsSync";
export * from "./core/media";
export * from "./core/progress/progressGates";
export * from "./core/search/debounce";
export * from "./core/search/search";
export * from "./core/webvtt";
export { type QrMatrix, qrMatrix } from "./qr";
export { createQueryClient } from "./query";
export type { KeyValueStore } from "./storage";
