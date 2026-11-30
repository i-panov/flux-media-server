// Текст для ErrorBoundary. Пустой message — нормальный случай (ошибка без
// сообщения или брошено не-Error), поэтому fallback подставляет вызывающая
// сторона.
export function errorMessage(error: unknown): string {
	if (error instanceof Error && typeof error.message === "string") {
		return error.message.trim();
	}
	return "";
}

export function resolveErrorMessage(error: unknown, fallback: string): string {
	const message = errorMessage(error);
	return message === "" ? fallback : message;
}
