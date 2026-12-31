package clikit_test

import (
	"bytes"
	"errors"
	"flag"
	"strings"
	"testing"

	"github.com/ianflanagan1/clikit"
)

// output is what one call to clikit.Run wrote and returned.
type output struct {
	stdout string
	stderr string
	err    error
}

// newProgram returns a program whose global --name flag is its dependency,
// with two subcommands: greet, which loads it and prints a greeting, and
// echo, which prints its arguments and never loads it.
func newProgram(loads *int) clikit.Program[string] {
	return clikit.Program[string]{
		Name: "demo",
		Commands: []clikit.Command[string]{
			{Name: "greet", Summary: "greet the --name given", Description: "", ArgumentsUsage: "", Run: func(invocation clikit.Invocation[string]) error {
				if err := clikit.ParseNoArguments(invocation.FlagSet, invocation.Arguments); err != nil {
					return err
				}
				name, err := invocation.Load()
				if err != nil {
					return err
				}
				_, err = invocation.Stdout.Write([]byte("hello " + name + "\n"))
				return err
			}},
			{Name: "echo", Summary: "print the arguments", Description: "Print the words given, with a space between each.\n\nPrints an empty line when there are none.", ArgumentsUsage: "<word>...", Run: func(invocation clikit.Invocation[string]) error {
				loud := invocation.FlagSet.Bool("loud", false, "print in capitals")
				if err := invocation.FlagSet.Parse(invocation.Arguments); err != nil {
					return err
				}
				text := strings.Join(invocation.FlagSet.Args(), " ")
				if *loud {
					text = strings.ToUpper(text)
				}
				_, err := invocation.Stdout.Write([]byte(text + "\n"))
				return err
			}},
		},
		Setup: func(flagSet *flag.FlagSet) func() (string, error) {
			name := flagSet.String("name", "", "who to greet")
			return func() (string, error) {
				*loads++
				if *name == "" {
					return "", errors.New("--name is required")
				}
				return *name, nil
			}
		},
	}
}

func run(t *testing.T, loads *int, arguments ...string) output {
	t.Helper()
	var stdout, stderr bytes.Buffer
	err := clikit.Run(newProgram(loads), arguments, &stdout, &stderr)
	return output{stdout: stdout.String(), stderr: stderr.String(), err: err}
}

func TestTheSubcommandRunsWithTheDependenciesTheGlobalFlagsBuild(t *testing.T) {
	loads := 0
	got := run(t, &loads, "--name", "Ada", "greet")

	if got.err != nil {
		t.Fatalf("Run() error = %v", got.err)
	}
	if want := "hello Ada\n"; got.stdout != want {
		t.Errorf("stdout = %q, want %q", got.stdout, want)
	}
}

func TestDependenciesThatFailToBuildAreTheSubcommandsError(t *testing.T) {
	loads := 0
	got := run(t, &loads, "greet")

	if got.err == nil || got.err.Error() != "--name is required" {
		t.Errorf("Run() error = %v, want %q", got.err, "--name is required")
	}
}

func TestASubcommandThatDoesNotAskForTheDependenciesNeverBuildsThem(t *testing.T) {
	loads := 0
	got := run(t, &loads, "echo", "a", "b")

	if got.err != nil {
		t.Fatalf("Run() error = %v", got.err)
	}
	if want := "a b\n"; got.stdout != want {
		t.Errorf("stdout = %q, want %q", got.stdout, want)
	}
	if loads != 0 {
		t.Errorf("dependencies built %d times, want 0", loads)
	}
}

func TestASubcommandParsesItsOwnFlags(t *testing.T) {
	loads := 0
	got := run(t, &loads, "echo", "--loud", "a")

	if got.err != nil {
		t.Fatalf("Run() error = %v", got.err)
	}
	if want := "A\n"; got.stdout != want {
		t.Errorf("stdout = %q, want %q", got.stdout, want)
	}
}

func TestAnArgumentAfterASubcommandThatTakesNoneIsAnError(t *testing.T) {
	loads := 0
	got := run(t, &loads, "--name", "Ada", "greet", "extra")

	if got.err == nil || got.err.Error() != "demo greet: unexpected arguments: [extra]" {
		t.Errorf("Run() error = %v, want one naming the unexpected argument", got.err)
	}
}

func TestAnUnknownSubcommandIsAnErrorNamingIt(t *testing.T) {
	loads := 0
	got := run(t, &loads, "frobnicate")

	if got.err == nil || !strings.Contains(got.err.Error(), `unknown subcommand "frobnicate"`) {
		t.Errorf("Run() error = %v, want one naming the unknown subcommand", got.err)
	}
}

func TestAnUnknownGlobalFlagIsAnError(t *testing.T) {
	loads := 0
	got := run(t, &loads, "--nope", "greet")

	if got.err == nil || !strings.Contains(got.err.Error(), "-nope") {
		t.Errorf("Run() error = %v, want one naming the flag", got.err)
	}
}

func TestNoSubcommandIsAnErrorAndPrintsUsageListingEachSubcommand(t *testing.T) {
	loads := 0
	got := run(t, &loads)

	if got.err == nil {
		t.Error("Run() error = nil, want an error")
	}
	for _, want := range []string{"greet the --name given", "print the arguments", "-name"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, want)
		}
	}
}

func TestAskingForHelpPrintsUsageAndSucceeds(t *testing.T) {
	cases := []struct {
		name      string
		arguments []string
		wantUsage string
	}{
		{name: "for the program", arguments: []string{"-h"}, wantUsage: "Subcommands:"},
		{name: "for a subcommand", arguments: []string{"echo", "-h"}, wantUsage: "demo echo"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			loads := 0
			got := run(t, &loads, tc.arguments...)

			if got.err != nil {
				t.Errorf("Run() error = %v, want nil", got.err)
			}
			if !strings.Contains(got.stderr, tc.wantUsage) {
				t.Errorf("stderr = %q, want it to contain %q", got.stderr, tc.wantUsage)
			}
		})
	}
}

func TestHelpForASubcommandShowsItsArgumentsDescriptionAndFlags(t *testing.T) {
	cases := []struct {
		name       string
		subcommand string
		want       string
	}{
		{
			name:       "all of them",
			subcommand: "echo",
			want: "Usage: demo echo [flags] <word>...\n\n" +
				"Print the words given, with a space between each.\n\nPrints an empty line when there are none.\n\n" +
				"Flags:\n  -loud\n    \tprint in capitals\n",
		},
		{
			name:       "the summary and no flags, for one with only a summary",
			subcommand: "greet",
			want:       "Usage: demo greet\n\ngreet the --name given\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			loads := 0
			got := run(t, &loads, tc.subcommand, "-h")

			if got.err != nil {
				t.Errorf("Run() error = %v, want nil", got.err)
			}
			if got.stderr != tc.want {
				t.Errorf("stderr = %q, want %q", got.stderr, tc.want)
			}
			if got.stdout != "" {
				t.Errorf("stdout = %q, want none", got.stdout)
			}
		})
	}
}

func TestAnUnknownSubcommandFlagIsAnErrorAndPrintsTheSubcommandsUsage(t *testing.T) {
	loads := 0
	got := run(t, &loads, "echo", "--nope")

	if got.err == nil || !strings.Contains(got.err.Error(), "-nope") {
		t.Errorf("Run() error = %v, want one naming the flag", got.err)
	}
	if want := "Usage: demo echo [flags] <word>..."; !strings.Contains(got.stderr, want) {
		t.Errorf("stderr = %q, want it to contain %q", got.stderr, want)
	}
}

// failingWriter fails every write with err.
type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestUsageThatCannotBeWrittenIsAnError(t *testing.T) {
	broken := errors.New("stderr is closed")
	cases := []struct {
		name      string
		arguments []string
		wantText  string
	}{
		{name: "when help is asked for", arguments: []string{"-h"}, wantText: ""},
		{name: "when help for a subcommand is asked for", arguments: []string{"echo", "-h"}, wantText: ""},
		{name: "beside an unknown subcommand flag", arguments: []string{"echo", "--nope"}, wantText: "-nope"},
		{name: "beside the lack of a subcommand", arguments: []string{}, wantText: "no subcommand given"},
		{name: "beside an unknown flag", arguments: []string{"--nope"}, wantText: "-nope"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			loads := 0
			var stdout bytes.Buffer
			err := clikit.Run(newProgram(&loads), tc.arguments, &stdout, failingWriter{err: broken})

			if !errors.Is(err, broken) {
				t.Fatalf("Run() error = %v, want it to hold %v", err, broken)
			}
			if !strings.Contains(err.Error(), tc.wantText) {
				t.Errorf("Run() error = %v, want it to contain %q", err, tc.wantText)
			}
		})
	}
}
