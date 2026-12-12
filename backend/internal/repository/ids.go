package repository

// sameIDSet проверяет, что rows — это в точности набор ids: порядок не
// важен, повторы в ids запрещены. Так проверяем полный список для reorder.
func sameIDSet[T any](rows []T, idOf func(T) uint, ids []uint) bool {
	if len(rows) != len(ids) {
		return false
	}
	want := make(map[uint]struct{}, len(ids))
	for _, id := range ids {
		want[id] = struct{}{}
	}
	if len(want) != len(ids) {
		return false
	}
	for _, row := range rows {
		if _, ok := want[idOf(row)]; !ok {
			return false
		}
	}
	return true
}
