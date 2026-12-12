package handlers

import (
	"errors"
	"log"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"flux/internal/response"
)

// parseIDParam парсит идентификатор из параметра пути. Отрицательные
// значения отклоняются — иначе uint(id) превратил бы -1 в огромное число.
func parseIDParam(c *fiber.Ctx, name string) (uint, error) {
	v, err := c.ParamsInt(name)
	// Ноль — тоже невалиден: автоинкремент начинается с 1, а пропуск
	// нуля превращал бы кривой запрос в 404 вместо честного 400.
	if err != nil || v <= 0 {
		return 0, errors.New("invalid id")
	}
	return uint(v), nil
}

// pageSlice режет уже собранный список по limit/offset — для ответов, которые
// формируются в памяти (статусы заданий, содержимое каталога), а не запросом.
func pageSlice[T any](items []T, limit, offset int) []T {
	if limit <= 0 {
		return items
	}
	start := min(offset, len(items))
	end := min(start+limit, len(items))
	return items[start:end]
}

// repoError отвечает 404 для gorm.ErrRecordNotFound и 500 для прочих
// сбоев БД — иначе неполадки хранилища маскируются под «не найдено».
func repoError(c *fiber.Ctx, err error, notFoundMsg, serverMsg string) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return response.Error(c, fiber.StatusNotFound, notFoundMsg)
	}
	log.Printf("%s: %v", serverMsg, err)
	return response.Error(c, fiber.StatusInternalServerError, serverMsg)
}
