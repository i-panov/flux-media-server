import { useEffect, useState } from "react";
import { AccessibilityInfo } from "react-native";

// Системная настройка «уменьшить движение»: при true компоненты отключают
// scale/overshoot/слайд-анимации и сразу показывают конечное состояние.
export function useReducedMotion(): boolean {
	const [reduced, setReduced] = useState(false);
	useEffect(() => {
		let active = true;
		AccessibilityInfo.isReduceMotionEnabled()
			.then((enabled) => {
				if (active) setReduced(enabled);
			})
			.catch(() => undefined);
		const subscription = AccessibilityInfo.addEventListener(
			"reduceMotionChanged",
			(enabled) => {
				if (active) setReduced(enabled);
			},
		);
		return () => {
			active = false;
			subscription.remove();
		};
	}, []);
	return reduced;
}
