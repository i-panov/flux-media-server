import type { KeyValueStore } from "../storage";

// AuthTransport закрывает единственное платформенное различие API-слоя:
// web аутентифицируется httpOnly-куками, мобильный клиент — Bearer-токенами
// из защищённого хранилища. HTTP-вызовы (client.ts) платформенно нейтральны.
// Те же литералы, что у fetch, но без зависимости от DOM-типов.
export type CredentialsMode = "omit" | "same-origin" | "include";

export interface AuthTransport {
	authHeaders(): Promise<Record<string, string>>;
	credentials(): CredentialsMode | undefined;
	refresh(baseUrl: string, signal?: AbortSignal): Promise<void>;
}

export function createWebTransport(opts?: {
	credentials?: CredentialsMode;
}): AuthTransport {
	const credentials: CredentialsMode = opts?.credentials ?? "same-origin";
	return {
		authHeaders: (): Promise<Record<string, string>> => Promise.resolve({}),
		credentials: () => credentials,
		refresh: async (baseUrl: string, signal?: AbortSignal) => {
			// Сырой fetch: refresh сам себя обновлять не должен, сервер
			// читает refresh-токен из куки при пустом теле.
			const response = await fetch(`${baseUrl}/auth/refresh`, {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: "{}",
				credentials,
				signal,
			});
			if (!response.ok) {
				throw new RefreshError(
					response.status,
					`Token refresh failed: ${response.status}`,
				);
			}
		},
	};
}

// Отказ именно на refresh, а не исходный 401 запроса. status=0 —
// сеть/битый ответ (транзиентно), 401/400 — refresh-токен невалиден.
export class RefreshError extends Error {
	readonly status: number;

	constructor(status: number, message: string) {
		super(message);
		this.name = "RefreshError";
		this.status = status;
	}
}

export const ACCESS_TOKEN_KEY = "flux.access_token";
export const REFRESH_TOKEN_KEY = "flux.refresh_token";

const MALFORMED_RESPONSE_MESSAGE = "Token refresh failed: malformed response";

export interface TokenTransportOptions {
	/**
	 * Поколение сессии: logout, смена сервера и новый логин его увеличивают.
	 * Refresh, начатый в старом поколении, не должен писать токены в
	 * хранилище — иначе после выхода пара «воскресает».
	 */
	epoch?: () => number;
}

export function createTokenTransport(
	store: KeyValueStore,
	opts: TokenTransportOptions = {},
): AuthTransport {
	const epoch = opts.epoch ?? (() => 0);
	return {
		authHeaders: async (): Promise<Record<string, string>> => {
			const access = await store.get(ACCESS_TOKEN_KEY);
			return access === null ? {} : { Authorization: `Bearer ${access}` };
		},
		credentials: () => undefined,
		refresh: async (baseUrl: string, signal?: AbortSignal) => {
			const refreshToken = await store.get(REFRESH_TOKEN_KEY);
			if (refreshToken === null) {
				throw new RefreshError(401, "No refresh token stored");
			}
			const startedIn = epoch();
			const response = await fetch(`${baseUrl}/auth/refresh`, {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({ refresh_token: refreshToken }),
				signal,
			});
			if (!response.ok) {
				// 401/400 — refresh-токен мёртв: пара больше не нужна,
				// иначе каждый старт снова пытается им обновиться.
				// Удаляем только ту пару, которую отправляли: параллельный
				// логин мог уже записать новую.
				if (response.status === 401 || response.status === 400) {
					const stored = await store.get(REFRESH_TOKEN_KEY);
					if (epoch() === startedIn && stored === refreshToken) {
						await store.del(ACCESS_TOKEN_KEY);
						await store.del(REFRESH_TOKEN_KEY);
					}
				}
				throw new RefreshError(
					response.status,
					`Token refresh failed: ${response.status}`,
				);
			}
			const body: unknown = await response.json().catch(() => {
				throw new RefreshError(0, MALFORMED_RESPONSE_MESSAGE);
			});
			if (typeof body !== "object" || body === null) {
				throw new RefreshError(0, MALFORMED_RESPONSE_MESSAGE);
			}
			// API отдаёт успешные JSON в конверте {data: ...}; старый голый
			// ответ тоже принимаем, чтобы не ломать несовместимые версии.
			const envelope = body as { data?: unknown };
			const payload =
				typeof envelope.data === "object" && envelope.data !== null
					? envelope.data
					: body;
			const { token, refresh_token: nextRefresh } = payload as {
				token?: unknown;
				refresh_token?: unknown;
			};
			if (
				typeof token !== "string" ||
				token.length === 0 ||
				typeof nextRefresh !== "string" ||
				nextRefresh.length === 0
			) {
				throw new RefreshError(0, MALFORMED_RESPONSE_MESSAGE);
			}
			// Пока шёл запрос, пользователь мог выйти или сменить сервер:
			// чужую пару в хранилище не пишем.
			if (epoch() !== startedIn) {
				throw new RefreshError(0, "Session changed during refresh");
			}
			const stored = await store.get(REFRESH_TOKEN_KEY);
			if (stored !== refreshToken) {
				throw new RefreshError(0, "Refresh token changed during refresh");
			}
			await store.set(ACCESS_TOKEN_KEY, token);
			await store.set(REFRESH_TOKEN_KEY, nextRefresh);
		},
	};
}

export interface ApiConfig {
	baseUrl: string;
	transport: AuthTransport;
	/**
	 * Поколение сессии/сервера. Меняется при выходе, смене сервера и входе:
	 * refresh из старого поколения не пишет токены и не переиспользуется.
	 */
	sessionEpoch?: () => number;
	/** Терминальный refresh 401/400: платформа сбрасывает сессию. */
	onAuthFailure?: () => void | Promise<void>;
}

const defaultConfig: ApiConfig = {
	baseUrl: "/api",
	transport: createWebTransport(),
};

let currentConfig: ApiConfig = { ...defaultConfig };

export function configureApi(partial: Partial<ApiConfig>): void {
	currentConfig = { ...currentConfig, ...partial };
}

export function getApiConfig(): ApiConfig {
	return { ...currentConfig };
}

// Только для тестов: сбрасывает конфигурацию к веб-дефолту.
export function resetApiConfig(): void {
	currentConfig = { ...defaultConfig };
}
