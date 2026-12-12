package summary

import (
	"testing"
	"time"

	"github.com/Bahaaio/pomo/config"
	"github.com/stretchr/testify/assert"
)

func TestAddSession(t *testing.T) {
	tests := []struct {
		name              string
		taskType          config.TaskType
		elapsed           time.Duration
		wantWorkSessions  int
		wantWorkDuration  time.Duration
		wantBreakSessions int
		wantBreakDuration time.Duration
	}{
		{
			name:             "work session increments work",
			taskType:         config.WorkTask,
			elapsed:          10 * time.Minute,
			wantWorkSessions: 1,
			wantWorkDuration: 10 * time.Minute,
		},
		{
			name:              "break session increments break",
			taskType:          config.BreakTask,
			elapsed:           5 * time.Minute,
			wantBreakSessions: 1,
			wantBreakDuration: 5 * time.Minute,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var s SessionSummary

			s.AddSession(tt.taskType, tt.elapsed)

			assert.Equal(t, tt.wantWorkSessions, s.totalWorkSessions)
			assert.Equal(t, tt.wantWorkDuration, s.totalWorkDuration)
			assert.Equal(t, tt.wantBreakSessions, s.totalBreakSessions)
			assert.Equal(t, tt.wantBreakDuration, s.totalBreakDuration)
		})
	}
}

func TestAddDuration(t *testing.T) {
	t.Run("adds without incrementing the session count", func(t *testing.T) {
		var s SessionSummary

		s.AddDuration(config.WorkTask, 2*time.Minute)

		assert.Equal(t, 0, s.totalWorkSessions)
		assert.Equal(t, 2*time.Minute, s.totalWorkDuration)
	})

	t.Run("break duration goes to the break total", func(t *testing.T) {
		var s SessionSummary

		s.AddDuration(config.BreakTask, time.Minute)

		assert.Equal(t, 0, s.totalBreakSessions)
		assert.Equal(t, time.Minute, s.totalBreakDuration)
		assert.Zero(t, s.totalWorkDuration)
	})

	t.Run("accumulates across calls", func(t *testing.T) {
		var s SessionSummary

		s.AddDuration(config.WorkTask, time.Minute)
		s.AddDuration(config.WorkTask, 2*time.Minute)

		assert.Equal(t, 3*time.Minute, s.totalWorkDuration)
	})
}

func TestSetDatabaseUnavailable(t *testing.T) {
	var s SessionSummary

	assert.False(t, s.isDatabaseUnavailable)

	s.SetDatabaseUnavailable()

	assert.True(t, s.isDatabaseUnavailable)
}
