import { useState } from "react";
import { Animated } from "react-native";
import { motion } from "./tokens";
import { useReducedMotion } from "./useReducedMotion";

export interface PressScaleHandlers {
	readonly scaleStyle: { transform: { scale: Animated.Value }[] };
	readonly onPressIn: () => void;
	readonly onPressOut: () => void;
}

// Мягкое сжатие кнопки/карточки при нажатии; при reduced motion и на
// неинтерактивных карточках обработчики — no-op.
export function usePressScale(enabled = true): PressScaleHandlers {
	const reduced = useReducedMotion();
	const [scale] = useState(() => new Animated.Value(1));
	const animate = (toValue: number) => {
		if (!enabled || reduced) return;
		Animated.spring(scale, {
			toValue,
			useNativeDriver: true,
			speed: 28,
			bounciness: 4,
		}).start();
	};
	return {
		scaleStyle: { transform: [{ scale }] },
		onPressIn: () => animate(motion.pressScale),
		onPressOut: () => animate(1),
	};
}
