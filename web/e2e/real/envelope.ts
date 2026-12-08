// Чтение тел успешных JSON-ответов API с учётом конверта {data}.
// Реальный backend отдаёт успех через response.OK, поэтому сырой
// response.json() возвращает {data: <тело>}; разворот — здесь,
// приложение разворачивает через shared apiFetch.
export async function envelopeBody<T>(response: {
	json(): Promise<unknown>;
}): Promise<T> {
	const raw = await response.json();
	if (
		raw !== null &&
		typeof raw === "object" &&
		!Array.isArray(raw) &&
		"data" in raw
	) {
		return (raw as { data: T }).data;
	}
	return raw as T;
}
