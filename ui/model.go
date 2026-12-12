package ui

import (
	"context"
	"sync"
	"time"

	"github.com/Bahaaio/pomo/actions"
	"github.com/Bahaaio/pomo/config"
	"github.com/Bahaaio/pomo/ui/ascii"
	"github.com/Bahaaio/pomo/ui/colors"
	"github.com/Bahaaio/pomo/ui/confirm"
	"github.com/Bahaaio/pomo/ui/summary"
	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/timer"
	"github.com/charmbracelet/lipgloss"
)

type Model struct {
	// components
	progressBar   progress.Model
	confirmDialog confirm.Model
	help          help.Model

	// timer
	timer    timer.Model
	duration time.Duration
	elapsed  time.Duration

	// state
	cfg              config.Config
	width, height    int // window dimensions
	onSessionEnd     string
	sessionState     SessionState
	confirmStartTime time.Time
	currentTaskType  config.TaskType
	currentTask      config.Task
	sessionSummary   summary.SessionSummary
	isShortSession   bool
	longBreak        config.LongBreak
	cyclePosition    int             // for long break tracking
	commandsWg       *sync.WaitGroup // post commands wg
	commandsCancel   context.CancelFunc

	// ASCII art
	useTimerArt     bool
	timerFont       ascii.Font
	asciiTimerStyle lipgloss.Style

	// dependencies
	recorder       SessionRecorder
	runPostActions actions.Runner
}

// SessionRecorder persists completed sessions. A nil recorder means the
// database is unavailable and the session summary is kept in memory only.
type SessionRecorder interface {
	RecordSession(startedAt time.Time, duration time.Duration, taskType config.TaskType) error
}

func NewModel(
	taskType config.TaskType,
	cfg config.Config,
	recorder SessionRecorder,
	runPostActions actions.Runner,
) Model {
	task := cfg.Task(taskType)

	var timerFont ascii.Font
	timerStyle := lipgloss.NewStyle()

	if cfg.ASCIIArt.Enabled {
		timerFont = ascii.GetFont(cfg.ASCIIArt.Font)

		timerColor := colors.GetColor(cfg.ASCIIArt.Color)
		timerStyle = timerStyle.Foreground(timerColor)
	}

	sessionSummary := summary.SessionSummary{}

	if recorder == nil {
		// gracefully handle database connection failure
		// fallback to in-memory summary only
		sessionSummary.SetDatabaseUnavailable()
	}

	return Model{
		progressBar:   progress.New(progress.WithDefaultGradient()),
		confirmDialog: confirm.New(),
		help:          help.New(),

		timer:    timer.New(task.Duration),
		duration: task.Duration,

		cfg:             cfg,
		onSessionEnd:    cfg.OnSessionEnd,
		sessionState:    Running,
		currentTaskType: taskType,
		currentTask:     *task,
		sessionSummary:  sessionSummary,
		longBreak:       cfg.LongBreak,
		cyclePosition:   1,

		useTimerArt:     cfg.ASCIIArt.Enabled,
		timerFont:       timerFont,
		asciiTimerStyle: timerStyle,

		recorder:       recorder,
		runPostActions: runPostActions,
	}
}

type SessionState byte

const (
	Running SessionState = iota
	Paused
	ShowingConfirm
	WaitingForCommands // waiting for post commands before quitting
	Quitting
)

func (m Model) GetSessionSummary() summary.SessionSummary {
	return m.sessionSummary
}
