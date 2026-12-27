package handlers

import (
	"net/url"

	"github.com/gofiber/fiber/v2"

	"flux/internal/response"
)

// sendFilePath отправляет файл, экранируя путь как URI-путь: fasthttp
// декодирует percent-escapes и режет по '#'/'?', поэтому имена с %, #, ?
// без экранирования превращались бы в 404.
func sendFilePath(c *fiber.Ctx, path string) error {
	return c.SendFile((&url.URL{Path: path}).EscapedPath())
}

// sendFile не отдаёт клиенту текст ошибки fasthttp: он содержит путь ФС.
func sendFile(c *fiber.Ctx, path, message string) error {
	if err := sendFilePath(c, path); err != nil {
		return response.Error(c, fiber.StatusNotFound, message)
	}
	return nil
}
