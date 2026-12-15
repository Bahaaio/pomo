package cmd

import (
	"log"

	"github.com/Bahaaio/pomo/config"
	"github.com/spf13/cobra"
)

func (a *app) breakCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "break [duration]",
		Short: "Start a pomodoro break session",
		Example: `  pomo break       # Start a break session
  pomo break 15m   # Start 15 minute break session`,

		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			log.Println("breakCmd args:", args)
			return runTask(a.cfg, config.BreakTask, cmd)
		},
	}
}
