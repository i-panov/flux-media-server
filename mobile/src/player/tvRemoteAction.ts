// Что делать на событие пульта. Чистая функция без react-native:
// тестируется в Node, поэтому лежит отдельно от хука.
export type TVRemoteAction =
	| { type: "toggle" }
	| { type: "play" }
	| { type: "pause" }
	| { type: "seek"; delta: number }
	| null;

// react-native-tvos различает три кода: KEYCODE_MEDIA_PLAY_PAUSE -> "playPause",
// KEYCODE_MEDIA_PLAY -> "play", KEYCODE_MEDIA_PAUSE -> "pause" (плюс long-вариант
// "longPlayPause"). Пульты с раздельными кнопками присылают play/pause —
// поэтому обрабатываем все варианты, иначе кнопка на таком пульте молчит.
export function tvRemoteAction(
	eventType: string,
	playing: boolean,
): TVRemoteAction {
	switch (eventType) {
		case "playPause":
		case "longPlayPause":
			return { type: "toggle" };
		case "play":
			return playing ? null : { type: "play" };
		case "pause":
			return playing ? { type: "pause" } : null;
		case "left":
			return { type: "seek", delta: -10 };
		case "right":
			return { type: "seek", delta: 10 };
		case "rewind":
			return { type: "seek", delta: -30 };
		case "fastForward":
			return { type: "seek", delta: 30 };
		default:
			return null;
	}
}
