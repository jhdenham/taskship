package cli

import (
	"encoding/json"
	"errors"
	"fmt"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"

	"github.com/jhdenham/taskship/internal/core"
	"github.com/jhdenham/taskship/internal/display"
	"github.com/jhdenham/taskship/internal/home"
	"github.com/jhdenham/taskship/internal/store"
)

// Exit codes. Code 5 (backend/auth unavailable) is reserved for later
// commands.
const (
	exitOK           = 0
	exitFailure      = 1
	exitInvalidInput = 2
	exitNotFound     = 3
	exitAmbiguous    = 4
	exitLaunchFailed = 6
)

// Execute runs the root command cmd with args (without the program name),
// prints any error to stderr, and returns the exit code.
func Execute(cmd *cobra.Command, args []string) int {
	cmd.SetArgs(shortcut(cmd, args))
	err := cmd.Execute()
	if err == nil {
		return exitOK
	}
	if errors.Is(err, errDeclined) {
		return exitFailure
	}
	var agentExit agentExitError
	if errors.As(err, &agentExit) {
		return int(agentExit)
	}
	if store.IsReadOnly(err) {
		err = readOnlyError(err)
	}
	printError(cmd.ErrOrStderr(), err)
	var usage usageError
	switch {
	case errors.As(err, &usage), errors.Is(err, core.ErrInvalid):
		return exitInvalidInput
	case errors.Is(err, core.ErrNotFound):
		return exitNotFound
	case errors.Is(err, core.ErrAmbiguous):
		return exitAmbiguous
	case errors.Is(err, errLaunch):
		return exitLaunchFailed
	default:
		return exitFailure
	}
}

// shortcut rewrites "taskship PROJ-42 ..." to "taskship run PROJ-42 ...",
// and likewise for a short ID. Only a valid task ref or short ID that isn't
// a command is rewritten, so a mistyped command is still an unknown-command
// error.
func shortcut(root *cobra.Command, args []string) []string {
	if len(args) == 0 {
		return args
	}
	if _, _, _, err := core.ParseTaskHandle(args[0]); err != nil {
		return args
	}
	if cmd, _, err := root.Find(args[:1]); err == nil && cmd != root {
		return args
	}
	return append([]string{"run"}, args...)
}

// kindError is an error with its own message that is classified, for the
// exit code, like the error it wraps.
type kindError struct {
	msg string
	err error
}

func (e kindError) Error() string { return e.msg }
func (e kindError) Unwrap() error { return e.err }

// readOnlyError explains a write the database refused, which almost always
// means an agent's sandbox doesn't let taskship write to its folder.
func readOnlyError(err error) error {
	dir, derr := home.Dir()
	if derr != nil {
		return err
	}
	return kindError{fmt.Sprintf("can't write to %s\n\nIf an agent ran this command, its sandbox may block that folder. To allow it, see https://taskship.dev/docs/skill/#agent-sandboxes", display.Path(dir)), err}
}

// errDeclined ends a command the user declined to go on with. The command
// has already said what happened, so it isn't printed, but it exits 1.
var errDeclined = errors.New("declined")

// agentExitError ends a run whose agent exited with a nonzero code; taskship
// exits with the same code and prints nothing more.
type agentExitError int

func (e agentExitError) Error() string { return fmt.Sprintf("agent exited with code %d", int(e)) }

// errLaunch marks an agent that couldn't be launched (exit code 6).
var errLaunch = errors.New("agent launch failed")

// usageError marks bad command-line usage (wrong args, unknown flags).
type usageError struct{ error }

func (e usageError) Unwrap() error { return e.error }

func exactArgs(n int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := cobra.ExactArgs(n)(cmd, args); err != nil {
			return usageError{err}
		}
		return nil
	}
}

func rangeArgs(min, max int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := cobra.RangeArgs(min, max)(cmd, args); err != nil {
			return usageError{err}
		}
		return nil
	}
}

// openStore opens the local store, creating it on first use. Only call it
// from commands that need stored data, so metadata commands stay side-effect free.
func openStore(cmd *cobra.Command) (*store.Store, error) {
	dir, err := home.Dir()
	if err != nil {
		return nil, err
	}
	s, err := store.Open(cmd.Context(), dir)
	var newer *store.NewerSchemaError
	var backup *store.BackupError
	switch {
	case errors.As(err, &newer):
		return nil, kindError{fmt.Sprintf("%s was updated by a newer taskship version (schema %d; taskship %s supports up to %d)\n\n%s",
			display.Path(newer.Path), newer.Version, cmd.Root().Version, newer.Supported, updateHint(cmd)), err}
	case errors.As(err, &backup) && backup.Denied():
		return nil, readOnlyError(err)
	case errors.As(err, &backup):
		return nil, kindError{fmt.Sprintf("couldn't back up %s before updating it: %v\n\nYour data wasn't changed.", display.Path(backup.Path), backup.Err), err}
	case err != nil:
		return nil, err
	}
	if s.Backup() != "" {
		lipgloss.Fprintf(cmd.ErrOrStderr(), "Backed up your Taskship data to %s before updating it.\n", pathRef(s.Backup()))
	}
	return s, nil
}

func writeJSON(cmd *cobra.Command, v any) error {
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
