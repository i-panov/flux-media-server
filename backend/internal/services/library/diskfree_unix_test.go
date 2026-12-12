//go:build unix

package library

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDiskFreeBytesUnix(t *testing.T) {
	free := DiskFreeBytes(t.TempDir())
	assert.Greater(t, free, int64(0))

	// need <= 0 и пропуски — без ошибки.
	require.NoError(t, CheckDiskSpace(t.TempDir(), 0))
	require.NoError(t, CheckDiskSpace(t.TempDir(), -5))
	// Заведомо больше, чем есть, — ошибка.
	require.Error(t, CheckDiskSpace(t.TempDir(), free+1))
}
