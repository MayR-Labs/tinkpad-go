package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/MayR-Labs/tinkpad-go/internal/app"
	"github.com/MayR-Labs/tinkpad-go/internal/daemon"
	"github.com/MayR-Labs/tinkpad-go/internal/server"
	"github.com/MayR-Labs/tinkpad-go/internal/state"
)

var (
	daemonPort int
	statusJSON bool
)

var daemonCmd = &cobra.Command{
	Use:    "daemon",
	Short:  "Run Tinkpad in this terminal instead of the background",
	Hidden: true, // `tinkpad` starts it
	Args:   cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return daemon.Run(cmd.Context(), version(), daemonPort)
	},
}

var stopCmd = &cobra.Command{
	Use:     "stop",
	Aliases: []string{"kill", "close", "quit", "end"},
	Short:   "Stop Tinkpad and what it is running (also kill, close, quit, end)",
	Long:    "Stop Tinkpad, and any code that is still running in a pad. Your pads are kept\nfor the next time.",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		c, err := daemon.Find(cmd.Context())
		if err != nil {
			return err
		}
		if c == nil {
			info("Tinkpad isn't running.")
			return nil
		}
		s, err := c.Stop(cmd.Context())
		if err != nil {
			return err
		}
		if s.Running > 0 {
			success("Tinkpad stopped, and %s with it. Your pads are kept.", count(s.Running, "running pad"))
		} else {
			success("Tinkpad stopped. Your pads are kept.")
		}
		return nil
	},
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show whether Tinkpad is running, and where",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		dir, err := state.Dir()
		if err != nil {
			return err
		}
		c, err := daemon.Find(cmd.Context())
		if err != nil {
			return err
		}
		if c == nil {
			if statusJSON {
				fmt.Println(`{"running":false}`)
				return nil
			}
			info("Tinkpad isn't running.")
			plain("   Your pads and its log are in %s", dir)
			return nil
		}
		s, err := c.Status(cmd.Context())
		if err != nil {
			return err
		}
		if statusJSON {
			return json.NewEncoder(os.Stdout).Encode(struct {
				Running bool          `json:"running"`
				Address string        `json:"address"`
				Status  server.Status `json:"status"`
			}{true, server.Address(s.Port), s})
		}
		success("Tinkpad %s is running", s.Version)
		plain("   Address    %s", server.Address(s.Port))
		plain("   Since      %s (process %d)", s.Started.Local().Format("Mon 2 Jan, 15:04"), s.PID)
		plain("   Pads       %d, %d running", s.Pads, s.Numbers.Running)
		plain("   Projects   %d", s.Projects)
		plain("   Open in    %s", count(s.Pages, "window or tab"))
		if at := app.Find(); at != "" {
			plain("   App        %s", at)
		}
		plain("   Log        %s", filepath.Join(dir, state.LogFile))
		if v := version(); s.Version != v {
			warn("This command is %s. Run `tinkpad` to start using it.", v)
		}
		return nil
	},
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	if one, two, ok := strings.Cut(what, " or "); ok {
		return fmt.Sprintf("%d %ss or %ss", n, one, two)
	}
	return fmt.Sprintf("%d %ss", n, what)
}

func init() {
	daemonCmd.Flags().IntVar(&daemonPort, "port", 0, "port to try first")
	statusCmd.Flags().BoolVar(&statusJSON, "json", false, "print it as JSON")
	rootCmd.AddCommand(daemonCmd, stopCmd, statusCmd)
}
