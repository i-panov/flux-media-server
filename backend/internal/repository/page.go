package repository

import "gorm.io/gorm"

// page выполняет постраничную выборку и считает общее число строк по тому
// же фильтру. build каждый раз строит запрос заново: один *gorm.DB нельзя
// без Session использовать после завершающего метода (Count).
// limit <= 0 снимает ограничение — так вызывают тесты и внутренний код.
func page[T any](build func() *gorm.DB, limit, offset int) ([]T, int64, error) {
	var total int64
	if err := build().Model(new(T)).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	query := build()
	if limit > 0 {
		query = query.Limit(limit)
	}
	if offset > 0 {
		query = query.Offset(offset)
	}
	var rows []T
	if err := query.Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}
