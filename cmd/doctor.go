package cmd

import (
	"errors"
	"os"

	"github.com/spf13/cobra"

	"github.com/MayR-Labs/tinkpad-go/internal/detect"
	"github.com/MayR-Labs/tinkpad-go/internal/lang"
	"github.com/MayR-Labs/tinkpad-go/internal/utils"
)

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Show which languages are installed, and how to install the others",
	Args:  cobra.NoArgs,
	RunE: func(*cobra.Command, []string) error {
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		root := ""
		if p := detect.Find(dir); p != nil {
			root = p.Root
			names := ""
			for i, id := range p.Kinds {
				k, _ := lang.KindOf(id)
				if i > 0 {
					names += ", "
				}
				names += k.Name
			}
			plain("Project: %s (%s)\n", p.Root, names)
		}
		for i := range lang.Langs {
			l := &lang.Langs[i]
			got, err := l.Find(os.Environ(), root, "")
			if err == nil {
				plain("%s %-8s %-9s %s", utils.Colorize(utils.ColorGreen, "✓"), l.Name, got.Version, utils.Colorize(utils.ColorGray, got.Path))
				continue
			}
			why := err.Error()
			if errors.Is(err, lang.ErrMissing) {
				why = "not installed"
			}
			plain("%s %-8s %s", utils.Colorize(utils.ColorRed, "✗"), l.Name, why)
			for _, h := range l.Hints(os.Environ()) {
				plain("             %s", utils.Colorize(utils.ColorBlue, h.Command))
			}
			plain("             or see %s", l.URL)
		}
		return nil
	},
}

func init() { rootCmd.AddCommand(doctorCmd) }
