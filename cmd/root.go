// Package cmd defines Tinkpad's CLI commands (Cobra). Commands stay thin:
// the logic lives in internal/.
package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/MayR-Labs/tinkpad-go/internal/app"
	"github.com/MayR-Labs/tinkpad-go/internal/daemon"
	"github.com/MayR-Labs/tinkpad-go/internal/lang"
	"github.com/MayR-Labs/tinkpad-go/internal/pads"
	"github.com/MayR-Labs/tinkpad-go/internal/server"
	"github.com/MayR-Labs/tinkpad-go/internal/utils"
)

var (
	// Version is set at build time with -ldflags "-X .../cmd.Version=vX.Y.Z";
	// see useModuleVersion for `go install` builds.
	Version = "dev"

	openPort   int
	openPlain  bool
	openNone   bool
	openWindow bool
	openDir    string
)

var rootCmd = &cobra.Command{
	Use:   "tinkpad [language]",
	Short: "A scratchpad for running code in the browser, inside your project",
	Long: `Tinkpad opens a pad in the browser and runs what you write in it with the
languages you already have installed. On a Mac it can have an app of its own
instead: see tinkpad app.

In a project's folder, the pad runs inside the project: in a Laravel project it
starts the app first, so User::first() works. Elsewhere, name a language or
choose one in the pad.

It runs in the background, once. Running tinkpad again adds a pad to it.`,
	Example: `  tinkpad            # the project in this folder, or a pad that asks for a language
  tinkpad python     # a Python pad
  tinkpad php --plain   # PHP without this folder's project
  tinkpad stop`,
	Args: func(_ *cobra.Command, args []string) error {
		if len(args) > 1 {
			return fmt.Errorf("name one language: %s", pads.Names())
		}
		if len(args) == 1 {
			if _, ok := lang.Parse(args[0]); !ok {
				return fmt.Errorf("Tinkpad doesn't know %q. It runs %s", args[0], pads.Names())
			}
		}
		return nil
	},
	ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		ids := []string{}
		for _, k := range lang.Kinds {
			ids = append(ids, k.ID)
		}
		return ids, cobra.ShellCompDirectiveNoFileComp
	},
	SilenceUsage:  true,
	SilenceErrors: true, // Execute prints the error itself
	RunE:          runOpen,

	PersistentPostRun: func(cmd *cobra.Command, _ []string) { offerApp(cmd) },
}

// Execute runs the root command
func Execute() {
	useModuleVersion()
	if app.Opened() {
		if err := app.Run(appHost()); err != nil {
			printError(err)
			os.Exit(1)
		}
		return
	}
	rootCmd.Version = Version
	if err := rootCmd.Execute(); err != nil {
		printError(err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.SetVersionTemplate("tinkpad {{.Version}}\n")
	f := rootCmd.Flags()
	f.IntVarP(&openPort, "port", "p", 0, fmt.Sprintf("port to try first when Tinkpad starts (default %d)", server.DefaultPort))
	f.BoolVar(&openPlain, "plain", false, "leave this folder's project out")
	f.BoolVar(&openNone, "no-open", false, "print the link without opening the browser")
	f.BoolVarP(&openWindow, "window", "w", false, "open a browser tab, even if Tinkpad is open already")
	f.StringVarP(&openDir, "dir", "C", "", "the folder to open, instead of this one")
}

func version() string { return strings.TrimPrefix(Version, "v") }

// connect finds the daemon or starts it. One left from before an update is
// replaced, unless it is running something.
func connect(ctx context.Context) (c *daemon.Client, started bool, err error) {
	c, err = daemon.Find(ctx)
	if err != nil {
		return nil, false, err
	}
	if c != nil && c.Version != version() {
		if s, err := c.Status(ctx); err == nil && s.Running > 0 {
			warn("Tinkpad %s is still running code. Run `tinkpad stop` when it's done, to start using %s.", c.Version, version())
			return c, false, nil
		}
		if _, err := c.Stop(ctx); err != nil {
			return nil, false, err
		}
		c = nil
	}
	if c != nil {
		return c, false, nil
	}
	c, err = daemon.Start(ctx, openPort)
	return c, true, err
}

func runOpen(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	if !openNone && !openWindow {
		offerApp(cmd) // first, so that the pad opens in it
	}
	dir := openDir
	if dir == "" {
		dir = "."
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return fmt.Errorf("there's no folder %s", dir)
	}
	req := pads.Request{Dir: dir, Plain: openPlain, Env: os.Environ()}
	if len(args) == 1 {
		req.Kind = args[0]
	}
	c, started, err := connect(ctx)
	if err != nil {
		return err
	}
	got, err := c.Open(ctx, req)
	if err != nil {
		return err
	}
	what := "A new pad"
	switch {
	case got.Project != "":
		what = fmt.Sprintf("The %s pad for %s", got.Kind, got.Project)
	case got.Kind != "":
		what = "A " + got.Kind + " pad"
	}
	if !openNone && !openWindow && appUsable() && app.Find() != "" {
		if err := app.Open(version()); err == nil {
			success("%s is open in the Tinkpad app", what)
			return nil
		}
		info("The Tinkpad app didn't open, so this uses the browser.")
	}
	if got.Pages > 0 && !openWindow {
		success("%s is open in your Tinkpad tab: %s", what, server.Address(c.Port))
		return nil
	}
	success("%s is open", what)
	plain("\n   Open:  %s", utils.Colorize(utils.ColorBlue, got.Link))
	plain("   The link works once, on this computer. Run tinkpad again for another.\n")
	if openPort != 0 && openPort != c.Port {
		if started {
			info("Port %d is taken, so this uses %d.", openPort, c.Port)
		} else {
			info("Tinkpad was running already, on port %d. Run `tinkpad stop` first to change it.", c.Port)
		}
	}
	if started {
		plain("   Tinkpad keeps running in the background. `tinkpad stop` ends it.\n")
	}
	if !openNone && !truthy(os.Getenv("CI")) {
		if err := openBrowser(got.Link); err != nil {
			info("Couldn't open your browser: use the link above.")
		}
	}
	return nil
}

func truthy(s string) bool {
	switch strings.ToLower(s) {
	case "1", "true", "yes":
		return true
	}
	return false
}

// openBrowser opens u with the system's default handler
func openBrowser(u string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", u).Run()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
	}
	// xdg-open may stay for as long as the browser does
	c := exec.Command("xdg-open", u)
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}
