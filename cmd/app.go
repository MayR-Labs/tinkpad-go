package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/MayR-Labs/tinkpad-go/internal/app"
	"github.com/MayR-Labs/tinkpad-go/internal/daemon"
	"github.com/MayR-Labs/tinkpad-go/internal/pads"
	"github.com/MayR-Labs/tinkpad-go/internal/state"
	"github.com/MayR-Labs/tinkpad-go/internal/utils"
)

var (
	appRemove bool
	appNoOpen bool
)

var appCmd = &cobra.Command{
	Use:   "app",
	Short: "Make Tinkpad an app on this Mac, with its own window and icon",
	Long: `Makes the Tinkpad app and opens it. It is put together on this Mac from the
program you are running, in the Applications folder of your home folder, so
Spotlight and the Dock know it.

The app starts Tinkpad by itself, so you don't need a terminal or the address.
From then on, ` + "`tinkpad`" + ` opens its pads in the app instead of the browser.
After an update of Tinkpad, the app updates itself when you open it.`,
	Example: `  tinkpad app
  tinkpad app --remove   # back to the browser. Your pads are kept`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		if runtime.GOOS != "darwin" {
			return app.ErrOther
		}
		if appRemove {
			at, err := app.Remove()
			if err != nil {
				return err
			}
			// Whoever takes it away doesn't want to be asked about it
			if err := saveAppChoice(true); err != nil {
				return err
			}
			if at == "" {
				info("There is no Tinkpad app.")
			} else {
				success("Removed %s. Your pads are kept.", at)
			}
			return nil
		}
		if err := makeApp(); err != nil {
			return err
		}
		if appNoOpen {
			return nil
		}
		return app.Open(version())
	},
}

// shellEnvCmd is how the app learns what the person's shell sets
var shellEnvCmd = &cobra.Command{
	Use:    "shell-env",
	Hidden: true,
	Args:   cobra.NoArgs,
	RunE: func(*cobra.Command, []string) error {
		fmt.Print(os.Getenv("TINKPAD_MARK"))
		return json.NewEncoder(os.Stdout).Encode(os.Environ())
	},
}

func makeApp() error {
	at, err := app.Install(version())
	if err != nil {
		return err
	}
	success("Tinkpad is an app now: %s", at)
	return saveAppChoice(false) // forgets an earlier never
}

// ---------- asking about it ----------

const appFile = "app.json"

type appChoice struct {
	Never bool `json:"never"` // don't ask about the app
}

func saveAppChoice(never bool) error {
	dir, err := state.Dir()
	if err != nil {
		return err
	}
	return state.Save(dir, appFile, appChoice{never})
}

// appUsable tells whether an app makes sense here: on the screen of a Mac,
// with the usual pads
func appUsable() bool {
	return runtime.GOOS == "darwin" && os.Getenv("SSH_CONNECTION") == "" && os.Getenv(state.HomeEnv) == "" && !truthy(os.Getenv("CI"))
}

var offered bool

// offerApp asks a person without the app whether they want it. It asks after
// every command, until they say yes or never.
func offerApp(cmd *cobra.Command) {
	if offered || !appUsable() || app.Find() != "" {
		return
	}
	for c := cmd; c != nil; c = c.Parent() {
		switch c.Name() {
		case "app", "daemon", "shell-env", "completion", "help", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
			return
		}
	}
	for _, f := range []*os.File{os.Stdin, os.Stdout, os.Stderr} {
		if !term.IsTerminal(int(f.Fd())) {
			return // a script
		}
	}
	dir, err := state.Dir()
	if err != nil {
		return
	}
	var was appChoice
	if state.Load(dir, appFile, &was) != nil || was.Never {
		return
	}
	offered = true
	plain("\n%s", utils.Colorize(utils.ColorBlue, "Tinkpad can be an app on this Mac, with its own window and icon."))
	plain("Then you open it like any other app, without a terminal or an address to remember.")
	fmt.Fprint(os.Stderr, "Make the app? [Y]es, [n]ot now, ne[v]er: ")
	answer, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		plain("")
		return
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "", "y", "yes":
		if err := makeApp(); err != nil {
			printError(err)
			return
		}
		plain("   It is in the Applications folder of your home folder. `tinkpad app --remove` takes it away.\n")
	case "v", "never":
		if err := saveAppChoice(true); err != nil {
			printError(err)
			return
		}
		plain("   Fine. `tinkpad app` makes it if you change your mind.\n")
	default:
		plain("")
	}
}

// ---------- the app itself ----------

// appHost is what the window of the app needs
func appHost() app.Host {
	ctx := context.Background()
	return app.Host{
		Link: func(first bool) (string, error) {
			c, err := daemon.Find(ctx)
			if err != nil {
				return "", err
			}
			if c == nil || first && c.Version != version() {
				app.LoadShell() // what Tinkpad starts with
				if c, _, err = connect(ctx); err != nil {
					return "", err
				}
			}
			link, err := c.Link(ctx)
			if err != nil && c.Version != version() { // an older one, that is still running code
				if o, err := c.Open(ctx, pads.Request{Plain: true}); err == nil {
					return o.Link, nil
				}
			}
			return link, err
		},
		Running: func() int {
			c, err := daemon.Find(ctx)
			if err != nil || c == nil {
				return 0
			}
			s, err := c.Status(ctx)
			if err != nil {
				return 0
			}
			return s.Running
		},
		Stop: func() error {
			c, err := daemon.Find(ctx)
			if err != nil || c == nil {
				return err
			}
			_, err = c.Stop(ctx)
			return err
		},
	}
}

func init() {
	appCmd.Flags().BoolVar(&appRemove, "remove", false, "delete the app. Your pads are kept")
	appCmd.Flags().BoolVar(&appNoOpen, "no-open", false, "make the app without opening it")
	rootCmd.AddCommand(appCmd, shellEnvCmd)
}
