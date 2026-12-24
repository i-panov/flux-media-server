import Ionicons from "@expo/vector-icons/Ionicons";
import { useEffect, useState } from "react";
import { Animated } from "react-native";
import { useTheme } from "../theme/ThemeProvider";
import { useReducedMotion } from "../theme/useReducedMotion";

// Сердечко избранного с коротким pop только в момент включения; при
// reduced motion и при выключении — мгновенная смена иконки.
export function AnimatedHeart({
	active,
	size = 20,
	inactiveColor,
	activeColor,
}: {
	active: boolean;
	size?: number;
	inactiveColor?: string;
	activeColor?: string;
}) {
	const { colors } = useTheme();
	const reduced = useReducedMotion();
	const [scale] = useState(() => new Animated.Value(1));
	useEffect(() => {
		if (!active || reduced) {
			scale.setValue(1);
			return;
		}
		Animated.sequence([
			Animated.spring(scale, {
				toValue: 1.28,
				useNativeDriver: true,
				speed: 26,
				bounciness: 6,
			}),
			Animated.spring(scale, {
				toValue: 1,
				useNativeDriver: true,
				speed: 26,
				bounciness: 4,
			}),
		]).start();
		return () => scale.stopAnimation();
	}, [active, reduced, scale]);
	return (
		<Animated.View style={{ transform: [{ scale }] }}>
			<Ionicons
				name={active ? "heart" : "heart-outline"}
				size={size}
				color={
					active
						? (activeColor ?? colors.favorite)
						: (inactiveColor ?? colors.textMuted)
				}
			/>
		</Animated.View>
	);
}
