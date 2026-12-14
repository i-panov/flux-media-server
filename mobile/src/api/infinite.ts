import type { Paged } from "@flux/shared";

// Общий getNextPageParam для постраничных списков: следующая страница
// начинается там, где кончилась предыдущая, пока не достигнут total.
// Пустая страница при total > offset (гонка с удалением) тоже означает
// «дальше пусто» — иначе тот же offset запросился бы снова.
export function nextPageParam<T>(lastPage: Paged<T>): number | undefined {
	if (lastPage.items.length === 0) {
		return;
	}
	const fetched = lastPage.offset + lastPage.items.length;
	return fetched < lastPage.total ? fetched : undefined;
}
