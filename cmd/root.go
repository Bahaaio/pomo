// Package cmd provides the command-line interface for the pomo timer.
package cmd

import (
	"fmt"
	"io"
	"log"
	"os"

	"github.com/Bahaaio/pomo/config"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/gen2brain/beeep"
	"github.com/spf13/cobra"
)

const version = "1.2.1"

// app holds the state commands need once flags have been parsed.
type app struct {
	cfg config.Config
}

func Execute() error {
	a := &app{}
	return a.rootCmd().Execute()
}

func (a *app) rootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:     "pomo [work duration] [break duration]",
		Short:   "start a pomodoro work session",
		Version: version,
		Long: `pomo is a simple terminal-based Pomodoro timer

Start a work session with the default duration from your config file,
or specify a custom duration. The timer shows a progress bar and sends
desktop notifications when complete.`,
		Example: `  pomo                   # Start work session
  pomo 1h15m             # Start 1 hour 15 minute session
  pomo 45m 15m           # Start 45 minute work session with 15 minute break
  pomo -t "write report" # work session with custom title (or --title)`,

		Args:              cobra.MaximumNArgs(2),
		PersistentPreRunE: a.setup,
		RunE: func(cmd *cobra.Command, args []string) error {
			log.Println("rootCmd args:", args)
			return runTask(a.cfg, config.WorkTask, cmd)
		},
	}

	root.Flags().StringP(
		"title",
		"t",
		"",
		"work session title",
	)

	root.AddCommand(a.breakCmd())
	root.AddCommand(a.statsCmd())

	return root
}

// setup runs after flags are parsed and before any command's RunE.
func (a *app) setup(cmd *cobra.Command, _ []string) error {
	if err := initLogging(); err != nil {
		cmd.SilenceUsage = true
		return fmt.Errorf("failed to setup logging: %w", err)
	}

	log.Println("initializing config")
	cfg, err := config.Load()
	if err != nil {
		cmd.SilenceUsage = true
		return fmt.Errorf("could not load config: %w", err)
	}

	a.cfg = cfg
	beeep.AppName = config.AppName

	return nil
}

func initLogging() error {
	debugEnv := os.Getenv("DEBUG")
	if debugEnv == "" || debugEnv == "0" {
		log.SetOutput(io.Discard)
		return nil
	}

	if _, err := tea.LogToFile("debug.log", ""); err != nil {
		return err
	}

	log.SetFlags(log.Ltime)
	return nil
}
