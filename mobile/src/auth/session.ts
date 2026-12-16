import {
	ACCESS_TOKEN_KEY,
	ApiError,
	type AuthUser,
	fetchMe,
	REFRESH_TOKEN_KEY,
	RefreshError,
} from "@flux/shared";
import {
	type QueryClient,
	queryOptions,
	useQuery,
} from "@tanstack/react-query";
import {
	bumpSessionGeneration,
	currentSessionGeneration,
} from "../session/generation";
import { secureStore } from "../storage/secureStore";

export const sessionQueryKey = ["session"] as const;

// Logout/смена сервера: сначала выставляем null, чтобы mounted useSession
// увидели переход user → null и очистили очередь/скачанное. removeQueries
// с предикатом не трогает саму session-запись: иначе observer получил бы
// undefined, а следующий setQueryData(null) уже не дошёл бы до подписчиков.
export function markSessionSignedOut(queryClient: QueryClient): void {
	// Поколение меняется до очистки кэша: refresh и /auth/me, начатые
	// раньше, уже не смогут записать токены или вернуть старого user.
	bumpSessionGeneration();
	queryClient.setQueryData(sessionQueryKey, null);
	queryClient.removeQueries({
		predicate: (query) => query.queryKey[0] !== sessionQueryKey[0],
	});
}

// Первый кадр после обновления приложения нередко опережает сеть: тогда
// /auth/me падает не 401, а сетевой ошибкой, и AuthGate показывал «Ошибка».
// Повторяем транзиентные сбои, прежде чем показать экран ошибки.
const SESSION_RETRY_DELAYS_MS = [500, 1500, 3000];

function sleepWithSignal(ms: number, signal: AbortSignal): Promise<void> {
	return new Promise((resolve, reject) => {
		const onAbort = () => {
			clearTimeout(timer);
			reject(new Error("aborted"));
		};
		const timer = setTimeout(() => {
			signal.removeEventListener("abort", onAbort);
			resolve();
		}, ms);
		if (signal.aborted) {
			onAbort();
			return;
		}
		signal.addEventListener("abort", onAbort, { once: true });
	});
}

// Без сохранённых токенов сессии заведомо нет: не ходим на /auth/me и не
// показываем 5-секундный спиннер с экраном ошибки, если сервер временно
// недоступен. Пользователь сразу увидит штатный экран входа.
async function hasStoredTokens(): Promise<boolean> {
	try {
		const [access, refresh] = await Promise.all([
			secureStore.get(ACCESS_TOKEN_KEY),
			secureStore.get(REFRESH_TOKEN_KEY),
		]);
		return access !== null || refresh !== null;
	} catch {
		// Хранилище недоступно: пусть сетевой путь решит судьбу сессии.
		return true;
	}
}

async function fetchSession(signal: AbortSignal): Promise<AuthUser | null> {
	if (!(await hasStoredTokens())) {
		return null;
	}
	const generation = currentSessionGeneration();
	for (let attempt = 0; ; attempt += 1) {
		try {
			return await fetchMe(signal);
		} catch (error) {
			const retry = await handleSessionError(
				error,
				signal,
				generation,
				attempt,
			);
			if (retry) {
				continue;
			}
			return null;
		}
	}
}

// true — повторить запрос; false — сессии нет (ответ старого поколения или
// 401); прочие ошибки пробрасываются наружу после исчерпания попыток.
async function handleSessionError(
	error: unknown,
	signal: AbortSignal,
	generation: number,
	attempt: number,
): Promise<boolean> {
	// 401 — нет/протухла сессия. Сессия сменилась, пока шёл запрос, — это
	// ответ старого поколения: логин уже очистил queries, повтор не нужен.
	if (error instanceof ApiError && error.status === 401) {
		if (currentSessionGeneration() !== generation) {
			return false;
		}
		// Refresh не удался: мёртвая пара не должна переживать рестарт.
		try {
			await secureStore.del(ACCESS_TOKEN_KEY);
			await secureStore.del(REFRESH_TOKEN_KEY);
		} catch {
			// Хранилище недоступно — сессия всё равно null в памяти.
		}
		return false;
	}
	// 429 на refresh и битый/чужой ответ refresh: повторять бессмысленно и
	// вредно — каждый повтор снова жжёт refresh-лимитер. Пусть пользователь
	// повторит вручную после паузы.
	if (
		error instanceof RefreshError &&
		(error.status === 429 || error.status === 0)
	) {
		throw error;
	}
	// Сеть/5xx: повторяем с паузой, прежде чем показать экран ошибки.
	if (signal.aborted || attempt >= SESSION_RETRY_DELAYS_MS.length) {
		throw error;
	}
	await sleepWithSignal(SESSION_RETRY_DELAYS_MS[attempt] ?? 0, signal);
	if (currentSessionGeneration() !== generation) {
		return false;
	}
	return true;
}

export function sessionQueryOptions() {
	return queryOptions({
		queryKey: sessionQueryKey,
		queryFn: ({ signal }) => fetchSession(signal),
		staleTime: 60_000,
		retry: false,
	});
}

export function useSession(enabled = true) {
	return useQuery({ ...sessionQueryOptions(), enabled });
}
