// Package clikit runs a command-line program made of subcommands: it parses
// the program's global flags, picks the subcommand the first argument after
// them names, gives it a FlagSet of its own and runs it, and prints usage
// that lists every subcommand. The program supplies the subcommands and the
// dependencies they run with; clikit knows nothing of either.
package clikit

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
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

// Command is one subcommand: the name that selects it, its text for usage,
// and the function that runs it.
type Command[D any] struct {
	Name string

	// Summary is the line that describes it in the program's usage.
	Summary string

	// Description is what the subcommand's own usage says it does, in as many
	// lines as it takes. When it is empty, the usage shows Summary.
	Description string

	// ArgumentsUsage is how the subcommand's own usage shows its positional
	// arguments, such as "<branch>". It is empty when it takes none.
	ArgumentsUsage string

	Run func(invocation Invocation[D]) error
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
// returns nil. When usage can't be written, the error Run returns holds that
// failure too.
func Run[D any](program Program[D], arguments []string, stdout io.Writer, stderr io.Writer) error {
	// Global flags
	flagSet := flag.NewFlagSet(program.Name, flag.ContinueOnError)
	flagSet.SetOutput(stderr)
	// The flag package calls Usage, which returns nothing, from Parse.
	var usageErr error
	flagSet.Usage = func() { usageErr = writeUsage(stderr, flagSet, program.Commands) }
	load := program.Setup(flagSet)
	if err := flagSet.Parse(arguments); err != nil {
		return errors.Join(ignoreHelp(err), usageErr)
	}

	// Subcommand
	if flagSet.NArg() == 0 {
		return errors.Join(errors.New("no subcommand given"), writeUsage(stderr, flagSet, program.Commands))
	}
	subcommand, ok := findCommand(program.Commands, flagSet.Arg(0))
	if !ok {
		return fmt.Errorf("unknown subcommand %q: run %s -h for the list", flagSet.Arg(0), program.Name)
	}

	subcommandFlagSet := flag.NewFlagSet(program.Name+" "+subcommand.Name, flag.ContinueOnError)
	subcommandFlagSet.SetOutput(stderr)
	subcommandFlagSet.Usage = func() { usageErr = writeSubcommandUsage(stderr, subcommandFlagSet, subcommand) }
	err := subcommand.Run(Invocation[D]{
		FlagSet:   subcommandFlagSet,
		Arguments: flagSet.Args()[1:],
		Load:      load,
		Stdout:    stdout,
	})
	return errors.Join(ignoreHelp(err), usageErr)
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

// writeUsage writes the program's usage to output.
func writeUsage[D any](output io.Writer, flagSet *flag.FlagSet, commands []Command[D]) error {
	var text strings.Builder
	fmt.Fprintf(&text, "Usage: %s [flags] <subcommand> [arguments]\n\nSubcommands:\n", flagSet.Name())
	for _, listed := range commands {
		fmt.Fprintf(&text, "  %-12s %s\n", listed.Name, listed.Summary)
	}
	return writeWithFlags(output, text.String()+"\nFlags:\n", flagSet)
}

// writeSubcommandUsage writes the usage of subcommand, whose flags are those
// defined on flagSet, to output.
func writeSubcommandUsage[D any](output io.Writer, flagSet *flag.FlagSet, subcommand Command[D]) error {
	flagCount := 0
	flagSet.VisitAll(func(*flag.Flag) { flagCount++ })

	usage := "Usage: " + flagSet.Name()
	if flagCount > 0 {
		usage += " [flags]"
	}
	if subcommand.ArgumentsUsage != "" {
		usage += " " + subcommand.ArgumentsUsage
	}
	usage += "\n\n" + cmp.Or(subcommand.Description, subcommand.Summary) + "\n"
	if flagCount > 0 {
		usage += "\nFlags:\n"
	}
	return writeWithFlags(output, usage, flagSet)
}

// writeWithFlags writes usage, then the flags defined on flagSet, to output in
// one write. It has flagSet write its flags to the text first, since
// PrintDefaults doesn't say when a write fails.
func writeWithFlags(output io.Writer, usage string, flagSet *flag.FlagSet) error {
	var text strings.Builder
	text.WriteString(usage)
	flagSet.SetOutput(&text)
	flagSet.PrintDefaults()
	flagSet.SetOutput(output)
	if _, err := io.WriteString(output, text.String()); err != nil {
		return fmt.Errorf("writing usage: %w", err)
	}
	return nil
}
