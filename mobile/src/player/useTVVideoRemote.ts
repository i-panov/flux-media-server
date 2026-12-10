import { useTVEventHandler } from "react-native";
import { isTV } from "../tv/profile";
import { tvRemoteAction } from "./tvRemoteAction";

export type { TVRemoteAction } from "./tvRemoteAction";

// D-pad/медиа-клавиши телевизора: play/pause и seek без фокуса на кнопках.
export function useTVVideoRemote({
	position,
	playing,
	seek,
	play,
	pause,
	toggle,
}: {
	position: number;
	playing: boolean;
	seek: (seconds: number) => void;
	play: () => void;
	pause: () => void;
	toggle: () => void;
}): void {
	useTVEventHandler((event) => {
		if (!isTV) {
			return;
		}
		const action = tvRemoteAction(event.eventType, playing);
		switch (action?.type) {
			case "toggle":
				toggle();
				break;
			case "play":
				play();
				break;
			case "pause":
				pause();
				break;
			case "seek":
				seek(position + action.delta);
				break;
			default:
				break;
		}
	});
}
