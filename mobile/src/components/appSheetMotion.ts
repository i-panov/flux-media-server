// Анимация появления листа: slide-up в обычном режиме и мгновенное
// появление при системном reduced motion.
export function sheetAnimationType(reduced: boolean): "none" | "slide" {
	return reduced ? "none" : "slide";
}
