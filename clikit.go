// Package clikit runs a command-line program made of subcommands: it parses
// the program's global flags, picks the subcommand the first argument after
// them names, gives it a FlagSet of its own and runs it, and prints usage
// that lists every subcommand. The program supplies the subcommands and the
// dependencies they run with; clikit knows nothing of either.
package clikit

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

// Program is a command-line program: its name, its subcommands, and how its
// global flags become the dependencies the subcommands run with. D is the
// type of those dependencies, such as the program's config or a struct of the
// services built from it.
type Program[D any] struct {
	// Name is the program's name, as usage text shows it.
	Name string

	// Commands are the program's subcommands, in the order usage lists them.
	Commands []Command[D]

	// Setup defines the global flags on flagSet and returns the function
	// that builds the dependencies from them. Run calls Setup before parsing
	// the flags. It calls the function it returns only when a subcommand
	// asks for the dependencies, through Invocation.Load, so a subcommand
	// that needs none, such as version, works when they can't be built.
	Setup func(flagSet *flag.FlagSet) func() (D, error)
}

// Command is one subcommand: the name that selects it, a line for usage text,
// and the function that runs it.
type Command[D any] struct {
	Name    string
	Summary string
	Run     func(invocation Invocation[D]) error
}

// Invocation is what a subcommand runs with.
type Invocation[D any] struct {
	// FlagSet is the subcommand's own, named after the program and the
	// subcommand, with no flags defined. The subcommand defines its flags on
	// it and parses Arguments with it, or calls ParseNoArguments.
	FlagSet *flag.FlagSet

	// Arguments are the arguments after the subcommand's name.
	Arguments []string

	// Load builds the dependencies from the global flags, as Program.Setup
	// returned it. Each call builds them again.
	Load func() (D, error)

	// Stdout is where the subcommand writes its output. Errors go to the
	// caller of Run, as the error it returns.
	Stdout io.Writer
}

// Run parses the global flags at the start of arguments, then runs the
// subcommand named by the first argument after them, with the rest, and
// returns its error. Usage and flag errors are written to stderr. A request
// for help, -h or --help, before the subcommand or after it, prints usage and
// returns nil.
func Run[D any](program Program[D], arguments []string, stdout io.Writer, stderr io.Writer) error {
	// Global flags
	flagSet := flag.NewFlagSet(program.Name, flag.ContinueOnError)
	flagSet.SetOutput(stderr)
	flagSet.Usage = func() { writeUsage(stderr, flagSet, program.Commands) }
	load := program.Setup(flagSet)
	if err := flagSet.Parse(arguments); err != nil {
		return ignoreHelp(err)
	}

	// Subcommand
	if flagSet.NArg() == 0 {
		flagSet.Usage()
		return errors.New("no subcommand given")
	}
	subcommand, ok := findCommand(program.Commands, flagSet.Arg(0))
	if !ok {
		return fmt.Errorf("unknown subcommand %q: run %s -h for the list", flagSet.Arg(0), program.Name)
	}

	subcommandFlagSet := flag.NewFlagSet(program.Name+" "+subcommand.Name, flag.ContinueOnError)
	subcommandFlagSet.SetOutput(stderr)
	return ignoreHelp(subcommand.Run(Invocation[D]{
		FlagSet:   subcommandFlagSet,
		Arguments: flagSet.Args()[1:],
		Load:      load,
		Stdout:    stdout,
	}))
}

// ParseNoArguments parses arguments with flagSet and returns an error naming
// any argument left after the flags: the whole parsing of a subcommand that
// takes no positional arguments.
func ParseNoArguments(flagSet *flag.FlagSet, arguments []string) error {
	if err := flagSet.Parse(arguments); err != nil {
		return err
	}
	if flagSet.NArg() != 0 {
		return fmt.Errorf("%s: unexpected arguments: %v", flagSet.Name(), flagSet.Args())
	}
	return nil
}

func findCommand[D any](commands []Command[D], name string) (Command[D], bool) {
	for _, candidate := range commands {
		if candidate.Name == name {
			return candidate, true
		}
	}
	var zero Command[D]
	return zero, false
}

// ignoreHelp returns nil for flag.ErrHelp, which a FlagSet returns after
// printing the usage that -h or --help asked for.
func ignoreHelp(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	return err
}

func writeUsage[D any](output io.Writer, flagSet *flag.FlagSet, commands []Command[D]) {
	_, _ = fmt.Fprintf(output, "Usage: %s [flags] <subcommand> [arguments]\n\nSubcommands:\n", flagSet.Name())
	for _, listed := range commands {
		_, _ = fmt.Fprintf(output, "  %-12s %s\n", listed.Name, listed.Summary)
	}
	_, _ = fmt.Fprintln(output, "\nFlags:")
	flagSet.PrintDefaults()
}
