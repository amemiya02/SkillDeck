package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/skillx/skilldeck/internal/core"
	"github.com/skillx/skilldeck/internal/core/linker"
	"github.com/skillx/skilldeck/internal/core/store"
	"github.com/spf13/cobra"
)

// Semantic exit codes for deterministic scripting and agent integration.
const (
	ExitOK        = 0
	ExitGeneral   = 1
	ExitUsage     = 2
	ExitNotFound  = 3
	ExitConflict  = 4
	ExitUnhealthy = 5
)

// Version is set via ldflags during release builds.
var Version = "0.1.0-dev"

type exitError struct {
	code int
	kind string
	err  error
}

func (e *exitError) Error() string { return e.err.Error() }
func (e *exitError) Unwrap() error { return e.err }

type appContext struct {
	jsonOut  bool
	yes      bool
	homeDir  string
	userHome string
	stdout   io.Writer
	stderr   io.Writer
	isTTY    bool
	mgr      *core.Manager
	mgrOpts  core.ManagerOptions
}

func (a *appContext) manager() (*core.Manager, error) {
	if a.mgr != nil {
		return a.mgr, nil
	}
	opts := a.mgrOpts
	if a.homeDir != "" {
		opts.HomeDir = a.homeDir
	}
	if a.userHome != "" {
		opts.UserHome = a.userHome
	}
	mgr, err := core.NewManager(opts)
	if err != nil {
		return nil, err
	}
	a.mgr = mgr
	return mgr, nil
}

func (a *appContext) useColor() bool {
	if a.jsonOut || !a.isTTY {
		return false
	}
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	return true
}

func (a *appContext) style(code, text string) string {
	if !a.useColor() {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (a *appContext) writeJSON(v any) error {
	enc := json.NewEncoder(a.stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func detectTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// Run executes the CLI with custom args and writers and returns a semantic exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	return runWithOptions(args, stdout, stderr, core.ManagerOptions{})
}

func runWithOptions(args []string, stdout, stderr io.Writer, mgrOpts core.ManagerOptions) int {
	app := &appContext{
		stdout:  stdout,
		stderr:  stderr,
		isTTY:   detectTTY(stdout),
		mgrOpts: mgrOpts,
	}

	root := buildRootCmd(app)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(io.Discard) // We format and emit errors deterministically below.

	if err := root.Execute(); err != nil {
		code, kind := classifyError(err)
		if app.jsonOut {
			payload := map[string]any{
				"error":     err.Error(),
				"code":      kind,
				"exit_code": code,
			}
			var conflictErr *linker.ConflictError
			if errors.As(err, &conflictErr) {
				payload["conflict"] = conflictErr
			}
			enc := json.NewEncoder(stderr)
			_ = enc.Encode(payload)
		} else {
			fmt.Fprintf(stderr, "%s: %s\n", app.style("31;1", "error"), err.Error())
		}
		return code
	}
	return ExitOK
}

func classifyError(err error) (int, string) {
	var ee *exitError
	if errors.As(err, &ee) {
		return ee.code, ee.kind
	}
	if errors.Is(err, store.ErrSkillNotFound) {
		return ExitNotFound, "not_found"
	}
	if linker.IsConflict(err) {
		return ExitConflict, "conflict"
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "unknown command") ||
		strings.Contains(msg, "unknown flag") ||
		strings.Contains(msg, "required flag") ||
		strings.Contains(msg, "accepts ") && strings.Contains(msg, "arg") {
		return ExitUsage, "usage"
	}
	return ExitGeneral, "error"
}

func buildRootCmd(app *appContext) *cobra.Command {
	root := &cobra.Command{
		Use:           "sd",
		Short:         "SkillDeck — cross-platform Agent Skill Manager",
		Long:          "Deterministic CLI & MCP server for managing AI agent skills across Claude Code, Cursor, Codex, Gemini CLI, OpenCode, and project workspaces.",
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.PersistentFlags().BoolVar(&app.jsonOut, "json", false, "Emit deterministic JSON output")
	root.PersistentFlags().BoolVarP(&app.yes, "yes", "y", false, "Non-interactive mode (accept defaults without prompting)")
	root.PersistentFlags().StringVar(&app.homeDir, "home", "", "Override SkillDeck home directory (default $SKILLDECK_HOME or ~/.skilldeck)")

	root.AddCommand(
		newListCmd(app),
		newSearchCmd(app),
		newInspectCmd(app),
		newAddCmd(app),
		newAdoptCmd(app),
		newMergeCmd(app),
		newTrackCmd(app),
		newLinkCmd(app),
		newUnlinkCmd(app),
		newRemoveCmd(app),
		newUpdateCmd(app),
		newScanCmd(app),
		newDoctorCmd(app),
		newScaffoldCmd(app),
		newInitCmd(app),
		newAgentsCmd(app),
		newWorkspaceCmd(app),
		newMCPCmd(app),
		newUICmd(app),
		newVersionCmd(app),
	)

	return root
}
