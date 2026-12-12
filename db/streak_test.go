package db

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestCalculateStreak(t *testing.T) {
	now := time.Now()
	date := func(daysAgo int) string { return dateAt(now, daysAgo) }

	tests := []struct {
		name  string
		dates []string
		want  StreakStats
	}{
		{
			name:  "empty",
			dates: nil,
			want:  StreakStats{},
		},
		{
			name:  "today only",
			dates: []string{date(0)},
			want:  StreakStats{Current: 1, Best: 1},
		},
		{
			name:  "yesterday only",
			dates: []string{date(1)},
			want:  StreakStats{Current: 1, Best: 1},
		},
		{
			name:  "streak anchored at yesterday continues",
			dates: []string{date(1), date(2)},
			want:  StreakStats{Current: 2, Best: 2},
		},
		{
			name:  "today and yesterday",
			dates: []string{date(0), date(1)},
			want:  StreakStats{Current: 2, Best: 2},
		},
		{
			name:  "three day streak",
			dates: []string{date(0), date(1), date(2)},
			want:  StreakStats{Current: 3, Best: 3},
		},
		{
			name:  "gap breaks the current streak",
			dates: []string{date(0), date(3)},
			want:  StreakStats{Current: 1, Best: 1},
		},
		{
			// Current behavior: a single stale date never updates Best
			// because Best is only advanced when a consecutive pair is seen.
			name:  "only an old date",
			dates: []string{date(10)},
			want:  StreakStats{Current: 0, Best: 0},
		},
		{
			name:  "current streak shorter than best",
			dates: []string{date(0), date(1), date(6), date(7), date(8)},
			want:  StreakStats{Current: 2, Best: 3},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, calculateStreak(tt.dates))
		})
	}
}

func TestIsConsecutiveDate(t *testing.T) {
	tests := []struct {
		name         string
		date1, date2 string
		want         bool
	}{
		{
			name:  "consecutive days",
			date1: "2024-01-02",
			date2: "2024-01-01",
			want:  true,
		},
		{
			name:  "same day",
			date1: "2024-01-01",
			date2: "2024-01-01",
			want:  false,
		},
		{
			name:  "two day gap",
			date1: "2024-01-03",
			date2: "2024-01-01",
			want:  false,
		},
		{
			name:  "month boundary",
			date1: "2024-02-01",
			date2: "2024-01-31",
			want:  true,
		},
		{
			name:  "year boundary",
			date1: "2025-01-01",
			date2: "2024-12-31",
			want:  true,
		},
		{
			name:  "leap day",
			date1: "2024-03-01",
			date2: "2024-02-29",
			want:  true,
		},
		{
			name:  "invalid first date",
			date1: "not-a-date",
			date2: "2024-01-01",
			want:  false,
		},
		{
			name:  "invalid second date",
			date1: "2024-01-02",
			date2: "bad",
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isConsecutiveDate(tt.date1, tt.date2))
		})
	}
}
