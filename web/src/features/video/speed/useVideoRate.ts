import { type RefObject, useCallback, useEffect, useState } from "react";
import { initialVideoRate, persistVideoRate } from "./videoRate";

// Применяет скорость к <video> и переживает перемонтирование элемента
// (nonce меняется после ошибки потока): новый элемент стартует с 1.0.
export function useVideoRate(
	videoRef: RefObject<HTMLVideoElement | null>,
	nonce: number,
) {
	const [rate, setRate] = useState(initialVideoRate);
	// biome-ignore lint/correctness/useExhaustiveDependencies: nonce — триггер ремонта.
	useEffect(() => {
		const el = videoRef.current;
		if (el !== null) {
			el.playbackRate = Number(rate);
		}
	}, [rate, nonce]);

	const changeRate = useCallback((value: string | null) => {
		if (value === null) {
			return;
		}
		setRate(value);
		persistVideoRate(value);
	}, []);

	return { rate, changeRate };
}
