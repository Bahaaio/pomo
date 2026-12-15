package cmd

import (
	"fmt"
	"log"
	"time"

	"github.com/Bahaaio/pomo/actions"
	"github.com/Bahaaio/pomo/config"
	"github.com/Bahaaio/pomo/db"
	"github.com/Bahaaio/pomo/ui"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
)

func runTask(cfg config.Config, taskType config.TaskType, cmd *cobra.Command) error {
	task := cfg.Task(taskType)

	if err := parseArguments(cmd.Flags().Args(), task, cfg.Task(config.BreakTask)); err != nil {
		return err
	}

	if err := parseFlags(cmd, task); err != nil {
		return err
	}

	log.Printf("starting %v session: %v", task.Title, task.Duration)

	store, err := db.Connect()
	var recorder ui.SessionRecorder

	if err != nil {
		log.Printf("failed to initialize database: %v", err)
	} else {
		defer store.Close()
		recorder = dbSessionRecorder{repo: db.NewSessionRepo(store)}
	}

	m := ui.NewModel(taskType, cfg, recorder, actions.RunPostActions)
	p := tea.NewProgram(m, tea.WithAltScreen())

	finalModel, err := p.Run()
	if err != nil {
		cmd.SilenceUsage = true
		return err
	}

	// print session summary
	finalModel.(ui.Model).GetSessionSummary().Print()

	return nil
}

// dbSessionRecorder adapts the database repository to the UI's session recorder.
type dbSessionRecorder struct {
	repo *db.SessionRepo
}

func (r dbSessionRecorder) RecordSession(startedAt time.Time, duration time.Duration, taskType config.TaskType) error {
	return r.repo.CreateSession(startedAt, duration, db.GetSessionType(taskType))
}

// parses the arguments and sets the duration
// returns an error if the duration is invalid
func parseArguments(args []string, task *config.Task, breakTask *config.Task) error {
	if len(args) > 0 {
		var err error
		task.Duration, err = time.ParseDuration(args[0])
		if err != nil {
			return fmt.Errorf("invalid duration: '%v'", args[0])
		}

		if len(args) > 1 {
			breakTask.Duration, err = time.ParseDuration(args[1])
			if err != nil {
				return fmt.Errorf("invalid break duration: '%v'", args[1])
			}
		}
	}

	return nil
}

// parses the flags and applies them to the task being started
func parseFlags(cmd *cobra.Command, task *config.Task) error {
	title, _ := cmd.Flags().GetString("title")

	// discard empty title
	if title != "" {
		task.Title = title
	}

	return nil
}
