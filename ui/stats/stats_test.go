package stats

import (
	"errors"
	"testing"
	"time"

	"github.com/Bahaaio/pomo/db"
	"github.com/Bahaaio/pomo/ui/stats/components"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errFetch = errors.New("fetch failed")

type fakeReader struct {
	allTime   db.AllTimeStats
	weekly    []db.DailyStat
	monthly   []db.DailyStat
	streak    db.StreakStats
	failOn    string
	monthArgs []int
}

func (f *fakeReader) GetAllTimeStats() (db.AllTimeStats, error) {
	if f.failOn == "all" {
		return db.AllTimeStats{}, errFetch
	}
	return f.allTime, nil
}

func (f *fakeReader) GetWeeklyStats() ([]db.DailyStat, error) {
	if f.failOn == "weekly" {
		return nil, errFetch
	}
	return f.weekly, nil
}

func (f *fakeReader) GetLastMonthsStats(numberOfMonths int) ([]db.DailyStat, error) {
	f.monthArgs = append(f.monthArgs, numberOfMonths)
	if f.failOn == "monthly" {
		return nil, errFetch
	}
	return f.monthly, nil
}

func (f *fakeReader) GetStreakStats() (db.StreakStats, error) {
	if f.failOn == "streak" {
		return db.StreakStats{}, errFetch
	}
	return f.streak, nil
}

func TestFetchStats(t *testing.T) {
	reader := &fakeReader{
		allTime: db.AllTimeStats{
			TotalSessions:      3,
			TotalWorkDuration:  30 * time.Minute,
			TotalBreakDuration: 5 * time.Minute,
		},
		weekly:  []db.DailyStat{{Date: "2024-01-01", WorkDuration: 10 * time.Minute}},
		monthly: []db.DailyStat{{Date: "2024-01-01", WorkDuration: 20 * time.Minute}},
		streak:  db.StreakStats{Current: 2, Best: 3},
	}

	msg := fetchStats(reader)

	got, ok := msg.(statsMsg)
	require.True(t, ok, "expected statsMsg, got %T", msg)

	assert.Equal(t, reader.allTime, got.allTimeStats)
	assert.Equal(t, reader.weekly, got.weeklyStats)
	assert.Equal(t, reader.monthly, got.monthlyStats)
	assert.Equal(t, reader.streak, got.streakStats)
	assert.Equal(t, []int{components.NumberOfMonths}, reader.monthArgs)
}

func TestFetchStatsErrors(t *testing.T) {
	tests := []struct {
		name   string
		failOn string
		want   string
	}{
		{name: "all time", failOn: "all", want: "failed to fetch all-time stats"},
		{name: "weekly", failOn: "weekly", want: "failed to fetch weekly stats"},
		{name: "monthly", failOn: "monthly", want: "failed to fetch heatmap stats"},
		{name: "streak", failOn: "streak", want: "failed to fetch streak stats"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := fetchStats(&fakeReader{failOn: tt.failOn})

			got, ok := msg.(errMsg)
			require.True(t, ok, "expected errMsg, got %T", msg)
			assert.EqualError(t, got.err, tt.want)
		})
	}
}

func TestFetchStatsNilReader(t *testing.T) {
	msg := fetchStats(nil)

	got, ok := msg.(errMsg)
	require.True(t, ok, "expected errMsg, got %T", msg)
	assert.EqualError(t, got.err, "failed to connect to the database")
}

func TestInitFetchesStats(t *testing.T) {
	reader := &fakeReader{streak: db.StreakStats{Current: 1, Best: 1}}

	msg := New(reader).Init()()

	_, ok := msg.(statsMsg)
	assert.True(t, ok, "expected statsMsg, got %T", msg)
}
