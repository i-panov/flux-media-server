package handlers_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// unmarshalData декодирует тело УСПЕШНОГО ответа API, разворачивая единый
// конверт {"data": ...} (см. response.OK). Дубликат helper'а из envelope_test.go
// для файлов внешнего тестового пакета. Для тел ошибок ({"error": ...}
// без конверта) использовать обычный json.Unmarshal.
func unmarshalData(t *testing.T, body []byte, v interface{}) {
	t.Helper()
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	require.NoError(t, json.NewDecoder(bytes.NewReader(body)).Decode(&env), "body: %s", string(body))
	require.NotEmpty(t, env.Data, "expected data envelope, body: %s", string(body))
	require.NoError(t, json.Unmarshal(env.Data, v), "data: %s", string(env.Data))
}

// decodeDataResp — то же, что unmarshalData, для ответов с потоковым телом.
func decodeDataResp(t *testing.T, resp *http.Response, v interface{}) {
	t.Helper()
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	require.NotEmpty(t, env.Data, "expected data envelope")
	require.NoError(t, json.Unmarshal(env.Data, v), "data: %s", string(env.Data))
}
