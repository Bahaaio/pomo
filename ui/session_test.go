package ui

import (
	"context"
	"io"
	"log"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Bahaaio/pomo/config"
	"github.com/Bahaaio/pomo/ui/confirm"
	"github.com/Bahaaio/pomo/ui/summary"
	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/timer"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	log.SetOutput(io.Discard)
	os.Exit(m.Run())
}

type recordedSession struct {
	startedAt time.Time
	duration  time.Duration
	taskType  config.TaskType
}

type fakeRecorder struct {
	sessions []recordedSession
	err      error
}

func (f *fakeRecorder) RecordSession(startedAt time.Time, duration time.Duration, taskType config.TaskType) error {
	f.sessions = append(f.sessions, recordedSession{
		startedAt: startedAt,
		duration:  duration,
		taskType:  taskType,
	})
	return f.err
}

type fakePostActions struct {
	calls int
	tasks []config.Task
	wg    *sync.WaitGroup
}

func (f *fakePostActions) run(ctx context.Context, task config.Task) *sync.WaitGroup {
	f.calls++
	f.tasks = append(f.tasks, task)

	if f.wg == nil {
		f.wg = &sync.WaitGroup{}
	}

	return f.wg
}

// pinConfig sets the global config that GetTask reads and restores it when the
// test ends.
func pinConfig(t *testing.T) config.Config {
	t.Helper()

	previous := config.C
	t.Cleanup(func() { config.C = previous })

	cfg := config.Config{
		OnSessionEnd: "quit",
		Work:         config.Task{Title: "work", Duration: 25 * time.Minute},
		Break:        config.Task{Title: "break", Duration: 5 * time.Minute},
		LongBreak:    config.LongBreak{Enabled: true, After: 4, Duration: 15 * time.Minute},
	}
	config.C = cfg

	return cfg
}

// newTestModel builds a Model without NewModel so tests control its
// dependencies.
func newTestModel(t *testing.T) *Model {
	t.Helper()

	cfg := pinConfig(t)
	task := config.C.Work

	return &Model{
		progressBar:   progress.New(),
		confirmDialog: confirm.New(),
		help:          help.New(),

		timer:    timer.New(task.Duration),
		duration: task.Duration,

		onSessionEnd:    cfg.OnSessionEnd,
		sessionState:    Running,
		currentTaskType: config.WorkTask,
		currentTask:     task,
		longBreak:       cfg.LongBreak,
		cyclePosition:   1,
	}
}

// newRecordingModel attaches a fake recorder to a test model.
func newRecordingModel(t *testing.T) (*Model, *fakeRecorder) {
	t.Helper()

	m := newTestModel(t)
	recorder := &fakeRecorder{}
	m.recorder = recorder

	return m, recorder
}

func keyRune(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

// printSummary captures what the session summary prints to stdout.
func printSummary(t *testing.T, s summary.SessionSummary) string {
	t.Helper()

	reader, writer, err := os.Pipe()
	require.NoError(t, err)

	original := os.Stdout
	os.Stdout = writer
	defer func() { os.Stdout = original }()

	s.Print()

	require.NoError(t, writer.Close())
	os.Stdout = original

	out, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.NoError(t, reader.Close())

	return string(out)
}

func TestNewModelWithRecorder(t *testing.T) {
	cfg := pinConfig(t)
	recorder := &fakeRecorder{}

	m := NewModel(config.WorkTask, cfg, recorder, nil)
	m.elapsed = time.Minute
	m.recordSession()

	assert.Equal(t, config.WorkTask, m.currentTaskType)
	assert.Equal(t, cfg.Work.Duration, m.duration)
	assert.Equal(t, recorder, m.recorder)
	assert.Nil(t, m.runPostActions)
	assert.NotContains(t, printSummary(t, m.GetSessionSummary()), "Not saved")
}

func TestNewModelWithoutRecorder(t *testing.T) {
	cfg := pinConfig(t)

	m := NewModel(config.WorkTask, cfg, nil, nil)
	m.elapsed = time.Minute
	m.recordSession()

	assert.Contains(t, printSummary(t, m.GetSessionSummary()), "Not saved (database unavailable)")
}

func TestGetPercent(t *testing.T) {
	tests := []struct {
		name     string
		duration time.Duration
		elapsed  time.Duration
		want     float64
	}{
		{name: "zero elapsed", duration: 10 * time.Minute, elapsed: 0, want: 0},
		{name: "half", duration: 10 * time.Minute, elapsed: 5 * time.Minute, want: 0.5},
		{name: "floors to two decimals", duration: 3 * time.Minute, elapsed: time.Minute, want: 0.33},
		{name: "complete", duration: 10 * time.Minute, elapsed: 10 * time.Minute, want: 1.0},
		{name: "past the end is not clamped", duration: 10 * time.Minute, elapsed: 11 * time.Minute, want: 1.1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel(t)
			m.duration = tt.duration
			m.elapsed = tt.elapsed

			assert.InDelta(t, tt.want, m.getPercent(), 1e-9)
		})
	}
}

func TestRecordSession(t *testing.T) {
	tests := []struct {
		name               string
		setup              func(*Model)
		wantSessions       int
		wantRecordedType   config.TaskType
		wantRecordedLength time.Duration
		wantSummaryOutput  string
	}{
		{
			name:               "normal session creates a work row",
			setup:              func(m *Model) { m.elapsed = 10 * time.Minute },
			wantSessions:       1,
			wantRecordedType:   config.WorkTask,
			wantRecordedLength: 10 * time.Minute,
			wantSummaryOutput:  "10m0s (1 session)",
		},
		{
			name: "break session is recorded as break",
			setup: func(m *Model) {
				m.currentTaskType = config.BreakTask
				m.elapsed = 5 * time.Minute
			},
			wantSessions:       1,
			wantRecordedType:   config.BreakTask,
			wantRecordedLength: 5 * time.Minute,
			wantSummaryOutput:  "5m0s (1 session)",
		},
		{
			name: "short session adds duration without a row",
			setup: func(m *Model) {
				m.isShortSession = true
				m.elapsed = 2 * time.Minute
			},
			wantSummaryOutput: "2m0s (0 sessions)",
		},
		{
			name:  "sub-second session is ignored",
			setup: func(m *Model) { m.elapsed = 500 * time.Millisecond },
		},
		{
			name:               "exactly one second is persisted",
			setup:              func(m *Model) { m.elapsed = time.Second },
			wantSessions:       1,
			wantRecordedType:   config.WorkTask,
			wantRecordedLength: time.Second,
			wantSummaryOutput:  "1s (1 session)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, recorder := newRecordingModel(t)
			tt.setup(m)

			m.recordSession()

			require.Len(t, recorder.sessions, tt.wantSessions)
			if tt.wantSessions > 0 {
				assert.Equal(t, tt.wantRecordedLength, recorder.sessions[0].duration)
				assert.Equal(t, tt.wantRecordedType, recorder.sessions[0].taskType)
			}

			out := printSummary(t, m.GetSessionSummary())
			if tt.wantSummaryOutput == "" {
				assert.Empty(t, out, "an empty summary prints nothing")
			} else {
				assert.Contains(t, out, tt.wantSummaryOutput)
			}
		})
	}

	t.Run("nil recorder does not panic and still updates the summary", func(t *testing.T) {
		m := newTestModel(t)
		m.elapsed = 10 * time.Minute

		assert.NotPanics(t, m.recordSession)
		assert.Contains(t, printSummary(t, m.GetSessionSummary()), "10m0s (1 session)")
	})
}

func TestRecordSessionUsesToday(t *testing.T) {
	m, recorder := newRecordingModel(t)
	m.elapsed = 10 * time.Minute

	m.recordSession()

	require.Len(t, recorder.sessions, 1)
	assert.WithinDuration(t, time.Now(), recorder.sessions[0].startedAt, time.Minute)
}

func TestStartSession(t *testing.T) {
	t.Run("cancels previous post actions", func(t *testing.T) {
		m := newTestModel(t)

		cancelled := false
		m.sessionState = Paused
		m.elapsed = 3 * time.Minute
		m.commandsWg = &sync.WaitGroup{}
		m.commandsCancel = func() { cancelled = true }

		task := config.Task{Title: "new break", Duration: 5 * time.Minute}
		cmd := m.startSession(config.BreakTask, task, true)

		assert.True(t, cancelled, "previous post actions should be cancelled")
		assert.Nil(t, m.commandsWg)
		assert.Nil(t, m.commandsCancel)
		assert.Equal(t, config.BreakTask, m.currentTaskType)
		assert.Equal(t, task, m.currentTask)
		assert.True(t, m.isShortSession)
		assert.Zero(t, m.elapsed)
		assert.Equal(t, task.Duration, m.duration)
		assert.Equal(t, task.Duration, m.timer.Timeout)
		assert.Equal(t, Running, m.sessionState)
		assert.NotNil(t, cmd, "starting a session must return commands")
	})

	t.Run("leaves running commands alone when onSessionEnd is start", func(t *testing.T) {
		m := newTestModel(t)
		m.onSessionEnd = "start"

		cancelled := false
		m.commandsWg = &sync.WaitGroup{}
		m.commandsCancel = func() { cancelled = true }

		m.startSession(config.BreakTask, config.C.Break, false)

		assert.False(t, cancelled, "start mode lets background commands finish")
	})
}

func TestNextSessionLongBreakCycle(t *testing.T) {
	t.Run("long break disabled starts the opposite task", func(t *testing.T) {
		m := newTestModel(t)
		m.longBreak.Enabled = false
		m.currentTaskType = config.WorkTask

		m.nextSession()

		assert.Equal(t, config.BreakTask, m.currentTaskType)
		assert.Equal(t, Running, m.sessionState)
		assert.False(t, m.isShortSession)
	})

	t.Run("long break disabled does not advance on breaks", func(t *testing.T) {
		m := newTestModel(t)
		m.longBreak.Enabled = false
		m.currentTaskType = config.BreakTask
		m.cyclePosition = 2

		m.nextSession()

		assert.Equal(t, 2, m.cyclePosition)
		assert.Equal(t, config.WorkTask, m.currentTaskType)
	})

	t.Run("break increments the cycle position", func(t *testing.T) {
		m := newTestModel(t)
		m.currentTaskType = config.BreakTask
		m.cyclePosition = 2

		m.nextSession()

		assert.Equal(t, 3, m.cyclePosition)
		assert.Equal(t, config.WorkTask, m.currentTaskType)
	})

	t.Run("work at the threshold starts a long break", func(t *testing.T) {
		m := newTestModel(t)
		m.currentTaskType = config.WorkTask
		m.cyclePosition = m.longBreak.After

		m.nextSession()

		assert.Equal(t, config.BreakTask, m.currentTaskType)
		assert.Equal(t, m.longBreak.Duration, m.duration)
		assert.Equal(t, "long break", m.currentTask.Title)
		assert.False(t, m.isShortSession)
	})

	t.Run("position above the threshold resets to one", func(t *testing.T) {
		m := newTestModel(t)
		m.currentTaskType = config.BreakTask
		m.cyclePosition = m.longBreak.After

		m.nextSession()

		assert.Equal(t, 1, m.cyclePosition)
		assert.Equal(t, config.WorkTask, m.currentTaskType)
	})
}

func TestShortSession(t *testing.T) {
	m := newTestModel(t)
	m.currentTaskType = config.WorkTask
	m.currentTask = config.C.Work

	m.shortSession()

	assert.Equal(t, 2*time.Minute, m.duration)
	assert.Equal(t, "short work", m.currentTask.Title)
	assert.True(t, m.isShortSession)
	assert.Equal(t, config.WorkTask, m.currentTaskType)
	assert.Equal(t, Running, m.sessionState)
}

func TestHandleKeys(t *testing.T) {
	t.Run("increase adds a minute", func(t *testing.T) {
		m := newTestModel(t)
		m.handleKeys(keyRune('k'))
		assert.Equal(t, 26*time.Minute, m.duration)
	})

	t.Run("reset restores the task duration", func(t *testing.T) {
		m := newTestModel(t)
		m.duration = 30 * time.Minute
		m.elapsed = 10 * time.Minute

		m.handleKeys(keyRune('h'))

		assert.Zero(t, m.elapsed)
		assert.Equal(t, m.currentTask.Duration, m.duration)
	})

	t.Run("space pauses and resumes", func(t *testing.T) {
		m := newTestModel(t)

		m.handleKeys(keyRune(' '))
		assert.Equal(t, Paused, m.sessionState)

		m.handleKeys(keyRune(' '))
		assert.Equal(t, Running, m.sessionState)
	})

	t.Run("space does not pause a completed session", func(t *testing.T) {
		m := newTestModel(t)
		m.elapsed = m.duration

		m.handleKeys(keyRune(' '))

		assert.Equal(t, Running, m.sessionState)
	})

	t.Run("skip records and starts the next session", func(t *testing.T) {
		for _, tt := range []struct {
			name string
			key  rune
		}{
			{name: "s key", key: 's'},
			{name: "l alias", key: 'l'},
		} {
			t.Run(tt.name, func(t *testing.T) {
				m, recorder := newRecordingModel(t)
				m.elapsed = 5 * time.Minute

				m.handleKeys(keyRune(tt.key))

				assert.Equal(t, config.BreakTask, m.currentTaskType)
				require.Len(t, recorder.sessions, 1)
				assert.Equal(t, 5*time.Minute, recorder.sessions[0].duration)
				assert.Equal(t, config.WorkTask, recorder.sessions[0].taskType)
			})
		}
	})

	t.Run("quit records then quits", func(t *testing.T) {
		m, recorder := newRecordingModel(t)
		m.elapsed = 5 * time.Minute

		cmd := m.handleKeys(keyRune('q'))

		assert.Equal(t, Quitting, m.sessionState)
		require.Len(t, recorder.sessions, 1)
		assert.Equal(t, 5*time.Minute, recorder.sessions[0].duration)
		require.NotNil(t, cmd)
		assert.Equal(t, tea.QuitMsg{}, cmd())
	})
}

func TestHandleWindowResize(t *testing.T) {
	tests := []struct {
		name      string
		width     int
		height    int
		wantWidth int
	}{
		// Hardcoded on purpose: the progress bar width is a rendering contract.
		{name: "wide window is capped", width: 100, height: 40, wantWidth: 80},
		{name: "narrow window shrinks", width: 40, height: 20, wantWidth: 32},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel(t)
			m.handleWindowResize(tea.WindowSizeMsg{Width: tt.width, Height: tt.height})

			assert.Equal(t, tt.width, m.width)
			assert.Equal(t, tt.height, m.height)
			assert.Equal(t, tt.wantWidth, m.progressBar.Width)
		})
	}
}

func TestHandleConfirmChoice(t *testing.T) {
	t.Run("confirm starts the next session", func(t *testing.T) {
		m := newTestModel(t)
		m.handleConfirmChoice(confirm.ChoiceMsg{Choice: confirm.Confirm})
		assert.Equal(t, config.BreakTask, m.currentTaskType)
		assert.Equal(t, Running, m.sessionState)
	})

	t.Run("short option starts a short work session", func(t *testing.T) {
		m := newTestModel(t)
		m.handleConfirmChoice(confirm.ChoiceMsg{Choice: confirm.ShortSession})
		assert.True(t, m.isShortSession)
		assert.Equal(t, config.WorkTask, m.currentTaskType)
		assert.Equal(t, 2*time.Minute, m.duration)
	})

	t.Run("cancel quits", func(t *testing.T) {
		m := newTestModel(t)
		m.handleConfirmChoice(confirm.ChoiceMsg{Choice: confirm.Cancel})
		assert.Equal(t, Quitting, m.sessionState)
	})
}

func TestBuildTimeLeft(t *testing.T) {
	tests := []struct {
		name    string
		timeout time.Duration
		want    string
	}{
		{name: "zero", timeout: 0, want: "00:00"},
		{name: "minutes and seconds", timeout: 65 * time.Second, want: "01:05"},
		{name: "with hours", timeout: time.Hour, want: "01:00:00"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel(t)
			m.useTimerArt = false
			m.timer.Timeout = tt.timeout
			assert.Equal(t, tt.want, m.buildTimeLeft())
		})
	}
}

// newCompletingModel returns a model whose session has just finished, with fake
// dependencies attached and notifications off so completion stays hermetic.
func newCompletingModel(t *testing.T, onSessionEnd string) (*Model, *fakeRecorder, *fakePostActions) {
	t.Helper()

	m, recorder := newRecordingModel(t)
	postActions := &fakePostActions{}

	m.runPostActions = postActions.run
	m.onSessionEnd = onSessionEnd
	m.elapsed = 5 * time.Minute
	m.currentTask.Notification.Enabled = false
	m.currentTask.Then = nil

	return m, recorder, postActions
}

func TestHandleCompletion(t *testing.T) {
	t.Run("quit records, runs post actions, then waits and quits", func(t *testing.T) {
		m, recorder, postActions := newCompletingModel(t, "quit")

		cmd := m.handleCompletion()

		assert.Equal(t, WaitingForCommands, m.sessionState)
		assert.Equal(t, 1, postActions.calls)
		assert.Equal(t, m.commandsWg, postActions.wg)
		require.Len(t, recorder.sessions, 1)
		assert.Equal(t, 5*time.Minute, recorder.sessions[0].duration)
		require.NotNil(t, cmd)

		assert.Equal(t, commandsDoneMsg{}, cmd())

		quitCmd := m.handleCommandsDone()
		assert.Equal(t, Quitting, m.sessionState)
		require.NotNil(t, quitCmd)
		assert.Equal(t, tea.QuitMsg{}, quitCmd())
	})

	t.Run("ask records, runs post actions, and shows the confirmation", func(t *testing.T) {
		m, recorder, postActions := newCompletingModel(t, "ask")

		cmd := m.handleCompletion()

		assert.Equal(t, ShowingConfirm, m.sessionState)
		assert.False(t, m.confirmStartTime.IsZero())
		assert.Equal(t, 1, postActions.calls)
		require.Len(t, recorder.sessions, 1)
		require.NotNil(t, cmd)
		assert.IsType(t, confirmTickMsg{}, cmd())
	})

	t.Run("start records, runs post actions, and begins the next session", func(t *testing.T) {
		m, recorder, postActions := newCompletingModel(t, "start")

		m.handleCompletion()

		assert.Equal(t, config.BreakTask, m.currentTaskType)
		assert.Equal(t, Running, m.sessionState)
		assert.Equal(t, 1, postActions.calls)
		require.Len(t, recorder.sessions, 1)
	})
}

func TestQuitWithoutPostActions(t *testing.T) {
	m := newTestModel(t)

	cmd := m.Quit()

	assert.Equal(t, Quitting, m.sessionState)
	require.NotNil(t, cmd)
	assert.Equal(t, tea.QuitMsg{}, cmd())
}
