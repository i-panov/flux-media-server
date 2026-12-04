export type UploadDestinationKind =
	| "standalone"
	| "series"
	| "film_series"
	| "franchise";

export interface UploadDestinationValue {
	kind: UploadDestinationKind;
	workID: number | null;
	seasonID: number | null;
	franchiseID: number | null;
}

export const EMPTY_DESTINATION: UploadDestinationValue = {
	kind: "standalone",
	workID: null,
	seasonID: null,
	franchiseID: null,
};
