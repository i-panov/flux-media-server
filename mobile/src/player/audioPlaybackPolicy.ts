// Чистая политика транспорта: её проверяют тесты, а провайдер и хуки
// только применяют решение. Так внешняя пауза (lock screen/шторка/потеря
// фокуса) не зависит от stale-намерения в ref.

export interface TogglePlaybackState {
	/** Фактическое состояние нативного плеера, а не намерение. */
	playing: boolean;
	/** Идёт загрузка/замена источника. */
	loading: boolean;
	/** Плеер буферизует уже запрошенное воспроизведение. */
	buffering: boolean;
	/** Последнее локальное намерение играть. */
	desiredPlaying: boolean;
}

// Пауза по тапу: играет — ставим паузу; грузится или буферизует начатое —
// отменяем намерение. Если играть никто не просил, это не пауза, а play:
// после внешней паузы desired может быть ещё true, но playing уже false.
// Загрузка без намерения играть — это первый play во время in-flight load:
// apply дочитает desired из ref и запустит звук, второй load не нужен.
export function shouldPauseOnToggle(state: TogglePlaybackState): boolean {
	return (
		state.playing ||
		(state.desiredPlaying && (state.loading || state.buffering))
	);
}
