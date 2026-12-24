import { useEffect, useState } from "react";

const QUERY = "(prefers-reduced-motion: reduce)";

// JS-часть reduced-motion: CSS-правило гасит переходы, а этот хук нужен
// компонентам, которые сами решают, запускать ли анимацию/показ состояния.
export function usePrefersReducedMotion(): boolean {
	const [reduced, setReduced] = useState(false);
	useEffect(() => {
		if (
			typeof window === "undefined" ||
			typeof window.matchMedia !== "function"
		) {
			return;
		}
		const media = window.matchMedia(QUERY);
		const update = () => setReduced(media.matches);
		update();
		media.addEventListener?.("change", update);
		return () => media.removeEventListener?.("change", update);
	}, []);
	return reduced;
}
