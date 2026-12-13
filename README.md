# clikit

Runs a Go command-line program made of subcommands, the same way in every
program: global flags, then a subcommand with flags and arguments of its own.

```
myapp [global flags] <subcommand> [subcommand flags] [arguments]
```

clikit parses the global flags, picks the subcommand, gives it its own
`flag.FlagSet`, runs it, and prints usage that lists every subcommand. The
program supplies the subcommands and the dependencies they run with; clikit
knows nothing of either. It uses only the standard library.

## Requirements

- Go 1.27 or later

## Install

```sh
go get github.com/ianflanagan1/clikit
```

## Usage

A program is a `clikit.Program[D]`, where `D` is whatever its subcommands run
with: its config, or a struct of the services built from it.

```go
func main() {
	program := clikit.Program[config.Config]{
		Name:     "myapp",
		Commands: cli.NewCommands(),
		Setup:    setup,
	}
	if err := clikit.Run(program, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "myapp:", err)
		os.Exit(1)
	}
}

// setup defines the global flags and returns the function that builds the
// dependencies from them.
func setup(flagSet *flag.FlagSet) func() (config.Config, error) {
	configFlag := appconfig.AddConfigFlag(flagSet, "myapp")
	return func() (config.Config, error) {
		effectiveConfig, err := appconfig.Load(configFlag, config.Parse)
		if err != nil {
			return config.Config{}, err
		}
		return effectiveConfig, nil
	}
}
```

Each subcommand is a `clikit.Command[D]`: a name, a one-line summary for usage,
and a function that gets a `clikit.Invocation[D]`:

```go
func runImport(invocation clikit.Invocation[config.Config]) error {
	dryRun := invocation.FlagSet.Bool("dry-run", false, "check the file without importing it")
	if err := invocation.FlagSet.Parse(invocation.Arguments); err != nil {
		return err
	}
	if invocation.FlagSet.NArg() != 1 {
		return errors.New("import: give one file to import")
	}

	cfg, err := invocation.Load()
	if err != nil {
		return err
	}
	// …
}
```

A subcommand that takes no flags or arguments of its own calls
`clikit.ParseNoArguments(invocation.FlagSet, invocation.Arguments)`.

## Behaviour

- **Dependencies are built only on request.** `Setup` runs before the global
  flags are parsed, to define them. The function it returns runs only when a
  subcommand calls `invocation.Load`, so a subcommand such as `version` works
  without a config file. Each call builds them again.
- **Help.** `-h` or `--help` before the subcommand prints the program's usage;
  after it, the subcommand's flags. Either way `Run` returns nil.
- **Errors.** No subcommand, an unknown subcommand, a bad flag, or the error a
  subcommand returns: `Run` returns it, and the program's `main` prints it and
  exits non-zero. A FlagSet prints its own flag errors and usage to stderr
  too, before `Run` returns.
- **Output.** A subcommand writes to `invocation.Stdout`. Usage and flag
  errors go to the stderr given to `Run`.

## Developing

Run `devbox run -- task setup` once after cloning: it turns on the git
pre-commit hook in `.githooks/`. Before each commit the hook runs `task
pre-commit`, which applies the fixers (formatting, imports, `go mod tidy`),
then runs vet, golangci-lint, the custom analyzers and the unit tests, as
[go-preset-ianf-strict-2](https://github.com/ianflanagan1/go-preset-ianf-strict-2)
gives them, and adds the fixers' changes to the commit. Stage everything
first (`git add -A`): the hook refuses a commit that leaves changes unstaged
or files untracked. `devbox run -- task check` is CI's version: it changes
nothing, fails where a fixer would change a file, and runs the integration
tests too. `devbox run -- task --list` lists the rest.

To run parallel Claude Code sessions, each in its own worktree, start each with
`task agent:start` from the repository root. That needs the agent-worktrees
repository checked out at `~/projects/go/agent-worktrees`; the other tasks work
without it.
