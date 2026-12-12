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

func runTask(taskType config.TaskType, cmd *cobra.Command) {
	task := taskType.GetTask()

	if err := parseArguments(cmd.Flags().Args(), task, &config.C.Break); err != nil {
		_ = cmd.Usage()
		die(err)
	}

	if err := parseFlags(cmd, &config.C.Work); err != nil {
		die(err)
	}

	log.Printf("starting %v session: %v", taskType.GetTask().Title, taskType.GetTask().Duration)

	store, err := db.Connect()
	var recorder ui.SessionRecorder

	if err != nil {
		log.Printf("failed to initialize database: %v", err)
	} else {
		defer store.Close()
		recorder = dbSessionRecorder{repo: db.NewSessionRepo(store)}
	}

	m := ui.NewModel(taskType, config.C, recorder, actions.RunPostActions)
	p := tea.NewProgram(m, tea.WithAltScreen())

	finalModel, err := p.Run()
	if err != nil {
		die(err)
	}

	// print session summary
	finalModel.(ui.Model).GetSessionSummary().Print()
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

// parses the flags and sets the title
func parseFlags(cmd *cobra.Command, workTask *config.Task) error {
	title, _ := cmd.Flags().GetString("title")

	// discard empty title
	if title != "" {
		workTask.Title = title
	}

	return nil
}
