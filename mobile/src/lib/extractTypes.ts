export type ExtractFailureKind =
	| "conflict"
	| "unavailable"
	| "rateLimited"
	| "failed";

export interface ExtractFailure {
	readonly kind: ExtractFailureKind;
	readonly message: string;
}

export type ExtractPhase = "starting" | "queued" | "processing";
