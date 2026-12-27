// Внутренний сентинел element-ошибок: провайдер подменяет его
// переводом t("player.errorBody"), сырые message из play() — как есть.
export const PLAYBACK_ERROR = "Playback failed";

export function playAudio(
	element: HTMLAudioElement,
	onError: (message: string) => void,
): void {
	void element.play().catch((error: unknown) => {
		const name = error instanceof Error ? error.name : "";
		// Быстрое переключение треков и блокировка autoplay — не сбой
		// воспроизведения: настоящие ошибки придут через событие error элемента.
		if (name === "AbortError" || name === "NotAllowedError") {
			return;
		}
		onError(error instanceof Error ? error.message : PLAYBACK_ERROR);
	});
}
