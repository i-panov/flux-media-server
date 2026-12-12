package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func verifyCode(t *testing.T, application *App, email, code string) *http.Response {
	t.Helper()
	body, err := json.Marshal(map[string]string{"email": email, "code": code})
	require.NoError(t, err)
	resp, err := application.Fiber.Test(testReq("POST", "/api/auth/verify-code", bytes.NewReader(body)))
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// Пустой код — некорректный запрос, а не неверная попытка: раньше он
// удалял действующий код, и любой отменял чужой вход, зная только email.
func TestAuthVerifyCodeEmptyCodeKeepsPendingCode(t *testing.T) {
	application := newTestApp(t)
	code, err := application.OTPStore.Generate("test@example.com")
	require.NoError(t, err)

	assert.Equal(t, fiber.StatusBadRequest, verifyCode(t, application, "test@example.com", "").StatusCode)

	assert.Equal(t, fiber.StatusOK, verifyCode(t, application, "test@example.com", code).StatusCode,
		"действующий код не должен сгореть из-за пустого")
}

// Оба эндпоинта обязаны приводить email к одному виду: request-code
// отбрасывал display-name, а verify-code сравнивал сырую строку — письмо
// с кодом приходило, но войти по нему было невозможно.
func TestAuthVerifyCodeAcceptsSameEmailFormsAsRequestCode(t *testing.T) {
	application := newTestApp(t)
	const rawEmail = "Tester <TEST@example.com>"

	body, err := json.Marshal(map[string]string{"email": rawEmail})
	require.NoError(t, err)
	resp, err := application.Fiber.Test(testReq("POST", "/api/auth/request-code", bytes.NewReader(body)))
	require.NoError(t, err)
	require.Equal(t, fiber.StatusOK, resp.StatusCode)
	var sent map[string]interface{}
	parseDataResp(t, resp, &sent)
	code, ok := sent["code"].(string)
	require.True(t, ok, "debug-режим возвращает код в ответе")

	resp = verifyCode(t, application, rawEmail, code)
	require.Equal(t, fiber.StatusOK, resp.StatusCode,
		"verify-code должен нормализовать email так же, как request-code")
	var verified map[string]interface{}
	parseDataResp(t, resp, &verified)
	user, ok := verified["user"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "test@example.com", user["email"])
}

func TestAuthVerifyCodeRejectsInvalidEmail(t *testing.T) {
	application := newTestApp(t)

	assert.Equal(t, fiber.StatusBadRequest, verifyCode(t, application, "not-an-email", "123456").StatusCode)
}
