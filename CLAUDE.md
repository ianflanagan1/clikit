# clikit

`devbox run -- task check` runs every check: vet, golangci-lint (with exhaustruct,
which requires every field in every struct literal, and exhaustive, which requires
every constant of an enum in each switch on it), the custom analyzers and the
tests.

The tools, tasks and linter settings come from go-preset-ianf-strict-2
(`~/projects/go/presets/ianf-strict-2`): `devbox.json` includes its
`plugin.json`, each task in `Taskfile.yml` runs the preset's task of the same
name from its `Taskfile.project.yml`, and golangci-lint reads the preset's
`.config/.golangci.yml`. Change a check, or the Go toolchain pin, there, not here.

The preset and the custom analyzers its `analyze` task runs aren't published
yet. Until they are, `go.work` (not committed) is a symlink to
`../shared.go.work`, the workspace the Go projects in `~/projects/go` share.
Create it with `ln -s ../shared.go.work go.work`.

clikit imports only the standard library. It knows nothing of config files:
a program defines `--config` with appconfig in its `Program.Setup`.

basicimporter (`~/projects/go/basicimporter`) is the first program that uses
it; check a change to the API against it.
