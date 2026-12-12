package db

import (
	"io"
	"log"
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	log.SetOutput(io.Discard)
	os.Exit(m.Run())
}

// newTestRepo returns a repository backed by an isolated in-memory database
// with the production schema. Never use Connect here: it writes the user's
// real database.
func newTestRepo(t *testing.T) *SessionRepo {
	t.Helper()

	sqlDB, err := sqlx.Open("sqlite", ":memory:")
	require.NoError(t, err)

	// modernc sqlite gives each connection its own memory database, so keep
	// the pool at one connection to see the same data everywhere.
	sqlDB.SetMaxOpenConns(1)

	require.NoError(t, createSchema(sqlDB))

	t.Cleanup(func() {
		require.NoError(t, sqlDB.Close())
	})

	return NewSessionRepo(sqlDB)
}

// dayAt returns noon on the day that is daysAgo days before base, in base's
// location. Noon keeps SQLite's UTC normalization of date() on the same
// calendar day for time zones within roughly UTC-12..UTC+12; tests assume
// that range.
func dayAt(base time.Time, daysAgo int) time.Time {
	d := base.AddDate(0, 0, -daysAgo)
	return time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, d.Location())
}

// dateAt is dayAt formatted the way calculateStreak expects.
func dateAt(base time.Time, daysAgo int) string {
	return dayAt(base, daysAgo).Format(DateFormat)
}

// seedSession inserts a session relative to base and fails the test if the
// insert fails.
func seedSession(t *testing.T, repo *SessionRepo, base time.Time, daysAgo int, duration time.Duration, sessionType SessionType) {
	t.Helper()
	require.NoError(t, repo.CreateSession(dayAt(base, daysAgo), duration, sessionType))
}

// statsByDate keys normalized stats by date so expectations read naturally.
func statsByDate(stats []DailyStat) map[string]DailyStat {
	byDate := make(map[string]DailyStat, len(stats))
	for _, stat := range stats {
		byDate[stat.Date] = stat
	}
	return byDate
}

func TestGetAllTimeStatsEmpty(t *testing.T) {
	repo := newTestRepo(t)

	stats, err := repo.GetAllTimeStats()
	require.NoError(t, err)

	assert.Equal(t, 0, stats.TotalSessions)
	assert.Zero(t, stats.TotalWorkDuration)
	assert.Zero(t, stats.TotalBreakDuration)
}

func TestGetAllTimeStatsAggregatesByType(t *testing.T) {
	repo := newTestRepo(t)
	now := time.Now()

	seedSession(t, repo, now, 0, 20*time.Minute, WorkSession)
	seedSession(t, repo, now, 1, 5*time.Minute, BreakSession)
	seedSession(t, repo, now, 2, 10*time.Minute, WorkSession)

	stats, err := repo.GetAllTimeStats()
	require.NoError(t, err)

	assert.Equal(t, 3, stats.TotalSessions)
	assert.Equal(t, 30*time.Minute, stats.TotalWorkDuration)
	assert.Equal(t, 5*time.Minute, stats.TotalBreakDuration)
}

func TestGetWeeklyStats(t *testing.T) {
	repo := newTestRepo(t)
	now := time.Now()

	seedSession(t, repo, now, 0, 20*time.Minute, WorkSession)
	seedSession(t, repo, now, 0, 5*time.Minute, BreakSession)
	seedSession(t, repo, now, 2, 15*time.Minute, WorkSession)
	// window boundary: day 6 is included, day 7 is not
	seedSession(t, repo, now, 6, 30*time.Minute, WorkSession)
	seedSession(t, repo, now, 7, 40*time.Minute, WorkSession)
	seedSession(t, repo, now, 10, time.Hour, WorkSession)

	stats, err := repo.GetWeeklyStats()
	require.NoError(t, err)
	require.Len(t, stats, 7)

	byDate := statsByDate(stats)

	assert.Equal(t, dateAt(now, 6), stats[0].Date)
	assert.Equal(t, dateAt(now, 0), stats[len(stats)-1].Date)

	// only work time counts; the break row contributes nothing
	assert.Equal(t, 20*time.Minute, byDate[dateAt(now, 0)].WorkDuration)
	assert.Equal(t, 15*time.Minute, byDate[dateAt(now, 2)].WorkDuration)
	assert.Equal(t, 30*time.Minute, byDate[dateAt(now, 6)].WorkDuration)

	// days without sessions are still present and zero
	assert.Zero(t, byDate[dateAt(now, 1)].WorkDuration)
	assert.Zero(t, byDate[dateAt(now, 3)].WorkDuration)

	// the day-7 and day-10 sessions are excluded
	var total time.Duration
	for _, stat := range stats {
		total += stat.WorkDuration
	}
	assert.Equal(t, 65*time.Minute, total)
}

func TestGetLastMonthsStats(t *testing.T) {
	repo := newTestRepo(t)
	now := time.Now()

	seedSession(t, repo, now, 0, 20*time.Minute, WorkSession)

	stats, err := repo.GetLastMonthsStats(1)
	require.NoError(t, err)
	require.NotEmpty(t, stats)

	// first day of the previous calendar month, stated independently of the
	// implementation's AddDate arithmetic.
	firstDay := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, now.Location()).Format(DateFormat)
	last := stats[len(stats)-1]

	assert.Equal(t, firstDay, stats[0].Date)
	assert.Equal(t, dateAt(now, 0), last.Date)
	assert.Equal(t, 20*time.Minute, last.WorkDuration)

	// no gaps and ascending order
	for i := 1; i < len(stats); i++ {
		prev, err := time.Parse(DateFormat, stats[i-1].Date)
		require.NoError(t, err)
		current, err := time.Parse(DateFormat, stats[i].Date)
		require.NoError(t, err)
		assert.Equal(t, prev.AddDate(0, 0, 1), current)
	}
}

func TestGetLastMonthsStatsMultipleMonths(t *testing.T) {
	repo := newTestRepo(t)
	now := time.Now()

	stats, err := repo.GetLastMonthsStats(2)
	require.NoError(t, err)
	require.NotEmpty(t, stats)

	firstDay := time.Date(now.Year(), now.Month()-2, 1, 0, 0, 0, 0, now.Location()).Format(DateFormat)

	assert.Equal(t, firstDay, stats[0].Date)
	assert.Equal(t, dateAt(now, 0), stats[len(stats)-1].Date)
}

func TestGetStreakStatsIgnoresBreakDays(t *testing.T) {
	repo := newTestRepo(t)
	now := time.Now()

	seedSession(t, repo, now, 0, 20*time.Minute, WorkSession)
	seedSession(t, repo, now, 1, 20*time.Minute, WorkSession)
	// A break-only day must not extend the streak; if it did, the three
	// consecutive calendar days would produce a streak of 3.
	seedSession(t, repo, now, 2, 5*time.Minute, BreakSession)

	stats, err := repo.GetStreakStats()
	require.NoError(t, err)

	assert.Equal(t, 2, stats.Current)
	assert.Equal(t, 2, stats.Best)
}

func TestGetStreakStatsOnlyBreaks(t *testing.T) {
	repo := newTestRepo(t)
	now := time.Now()

	seedSession(t, repo, now, 0, 5*time.Minute, BreakSession)
	seedSession(t, repo, now, 1, 5*time.Minute, BreakSession)

	stats, err := repo.GetStreakStats()
	require.NoError(t, err)

	assert.Equal(t, StreakStats{}, stats)
}

func TestNormalizeStats(t *testing.T) {
	// normalizeStats does not touch the database, so no connection is needed.
	repo := &SessionRepo{}

	t.Run("fills gaps and keeps ascending order", func(t *testing.T) {
		from := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
		to := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
		input := []DailyStat{
			{Date: "2024-01-02", WorkDuration: 5 * time.Minute},
		}

		normalized := repo.normalizeStats(from, to, input)
		require.Len(t, normalized, 3)

		assert.Equal(t, DailyStat{Date: "2024-01-01", WorkDuration: 0}, normalized[0])
		assert.Equal(t, DailyStat{Date: "2024-01-02", WorkDuration: 5 * time.Minute}, normalized[1])
		assert.Equal(t, DailyStat{Date: "2024-01-03", WorkDuration: 0}, normalized[2])
	})

	t.Run("drops input outside the range", func(t *testing.T) {
		from := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
		to := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
		input := []DailyStat{
			{Date: "2023-12-31", WorkDuration: 9 * time.Minute},
			{Date: "2024-01-02", WorkDuration: 5 * time.Minute},
			{Date: "2024-01-04", WorkDuration: 7 * time.Minute},
		}

		normalized := repo.normalizeStats(from, to, input)
		require.Len(t, normalized, 3)
		assert.Equal(t, 5*time.Minute, normalized[1].WorkDuration)
	})

	t.Run("empty range when from is after to", func(t *testing.T) {
		from := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
		to := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

		assert.Empty(t, repo.normalizeStats(from, to, nil))
	})
}
