package response

import (
	"reflect"

	"github.com/gofiber/fiber/v2"
)

// MaxPageSize — верхняя граница размера страницы (DoS-защита).
const MaxPageSize = 200

// ErrorResponse is the standard error envelope for all API responses.
type ErrorResponse struct {
	Error   string `json:"error"`
	Details string `json:"details,omitempty"`
}

// SuccessResponse — единый конверт успешных JSON-ответов API.
// Клиенты разворачивают data через shared apiFetch и валидируют
// внутренность своими zod-схемами без изменений.
type SuccessResponse struct {
	Data interface{} `json:"data"`
}

// OK sends a JSON success response wrapped in the standard envelope.
func OK(c *fiber.Ctx, data interface{}) error {
	return c.JSON(SuccessResponse{Data: data})
}

// Error sends a JSON error response with the given status code.
func Error(c *fiber.Ctx, status int, message string) error {
	return c.Status(status).JSON(ErrorResponse{Error: message})
}

// ClampPage ограничивает limit/offset допустимыми значениями:
// limit <= 0 заменяется на defLimit, предел сверху — MaxPageSize,
// отрицательный offset обнуляется.
func ClampPage(limit, offset, defLimit int) (int, int) {
	return ClampPageMax(limit, offset, defLimit, MaxPageSize)
}

// ClampPageMax — ClampPage со своим потолком страницы: например, список
// корзины отдаёт страницы больше MaxPageSize.
func ClampPageMax(limit, offset, defLimit, maxLimit int) (int, int) {
	if limit <= 0 {
		limit = defLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// Paginated — единый формат пагинированного ответа {items, total, limit, offset}.
// Пустая выборка из БД приходит nil-срезом: отдаём [], а не null — клиентские
// схемы ждут массив.
func Paginated(c *fiber.Ctx, items interface{}, total int64, limit, offset int) error {
	if v := reflect.ValueOf(items); v.Kind() == reflect.Slice && v.IsNil() {
		items = []struct{}{}
	}
	return OK(c, fiber.Map{
		"items":  items,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}
