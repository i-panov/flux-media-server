package library

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// stopWithin требует, чтобы Stop вернулся за timeout: Shutdown не должен
// висеть на фоновом проходе.
func stopWithin(t *testing.T, timeout time.Duration, what string, stop func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		t.Fatalf("%s did not return within %s", what, timeout)
	}
}

func TestMediaMaintenanceStopCancelsRunningPass(t *testing.T) {
	service := NewMediaMaintenanceService(nil, nil, nil)
	t.Cleanup(service.Stop)
	require.True(t, service.start("test", func(ctx context.Context) (int, int, error) {
		<-ctx.Done()
		return 0, 0, ctx.Err()
	}))
	require.True(t, service.Status().Running)

	stopWithin(t, 5*time.Second, "MediaMaintenanceService.Stop", service.Stop)

	state := service.Status()
	require.False(t, state.Running)
	require.False(t, state.FinishedAt.IsZero())
}

func TestMediaMaintenanceSurvivesPanicInPass(t *testing.T) {
	service := NewMediaMaintenanceService(nil, nil, nil)
	t.Cleanup(service.Stop)
	require.True(t, service.start("test", func(ctx context.Context) (int, int, error) {
		panic("maintenance exploded")
	}))

	stopWithin(t, 5*time.Second, "MediaMaintenanceService.Stop", service.Stop)

	// После паники проход нельзя оставлять «выполняющимся»: админ потерял бы
	// возможность запустить его повторно.
	state := service.Status()
	require.False(t, state.Running)
	require.Equal(t, "internal error", state.LastError)
	require.False(t, state.FinishedAt.IsZero())
}
