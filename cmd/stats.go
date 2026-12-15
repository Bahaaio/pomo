package cmd

import (
	"log"

	"github.com/Bahaaio/pomo/db"
	"github.com/Bahaaio/pomo/ui/stats"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
)

func (a *app) statsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stats",
		Args:  cobra.MaximumNArgs(0),
		Short: "Display Pomodoro statistics and productivity metrics",
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := db.Connect()
			var reader stats.Reader

			if err != nil {
				log.Printf("failed to connect to the database: %v", err)
			} else {
				defer store.Close()
				reader = db.NewSessionRepo(store)
			}

			m := stats.New(reader)
			p := tea.NewProgram(m, tea.WithAltScreen())

			if _, err := p.Run(); err != nil {
				cmd.SilenceUsage = true
				return err
			}

			return nil
		},
	}
}
