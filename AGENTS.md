# Agent guidance

## CLI and data boundaries
- **Shared runner & streams**: All three binaries (`csvtrace`, `mailtrace`, `icaltrace`) share `cmd/shared.Run`. Keep `stdout` reserved exclusively for query results, `-describe`, `-help`, `-version`, and `-input-type`/`-output-type` `list` output. Send all diagnostics, warnings, progress output, and errors to the invocation's configured `stderr` rather than global `os.Stdout`/`os.Stderr` or global loggers.
- **Exit codes**: Follow the README "Exit Codes and Streams" contract:
  - `0`: success, `-help`, `-version`, or `-describe`.
  - `1`: runtime failure (input read/open error, parse failure in strict mode, query execution error, output write/short-write error).
  - `2`: usage error (flag parse error, missing query without `-describe`, missing/invalid `-parser`, invalid query syntax).
  - Machine-detectable partial results (`-fail-on-partial`, tracked in #56 / PR #93): exit `3` after emitting retained valid output or `-describe` output when records were skipped in best-effort mode.
- **Input parsing & partial-result safety**: Treat input parsing, query evaluation, and output formatting as separate stages. Never silently drop invalid input records or return `nil, nil` for skipped records. Propagate semantic options (such as strict vs best-effort) through filename, stdin, and archive paths without re-applying stream transformations (`ReaderStreamMapper`, progressor).
- **Output error propagation**: Always capture and return writer, flush, short-write, and close errors across all output paths (including `tablewriter`-backed table outputs, #94).
- **Column & component identity**: Preserve ordered column identities and duplicate raw headers until name resolution is needed (#95); never silently overwrite columns or emit duplicate JSON object keys. Keep valid repeated native iCalendar properties distinct from tabular column collisions, and preserve calendar metadata/subcomponents (#59, #60, #97).

## Generated documentation & smoke contracts
- **`functions.md` is generated**: Never hand-edit `functions.md`. After modifying `funcs/`, regenerate with `go run ./cmd/docs/genfunctionmd` and verify `go test ./cmd/docs/genfunctionmd` (`TestFunctionsMDStaleness` and `TestExecuteGenerator`).
- **Doc alignment**: Keep `readme.MD`, `docs/reference/basic_language.md`, `docs/cookbook/cookbook.md`, and CLI `-help` output aligned with observed binary behavior, and verify via `go test ./cmd/docs/...` (`readme_smoke_test.go`, `cookbook_smoke_test.go`). Do not advertise unmerged or parked features as released.

## Testing boundaries & scenario conventions
- **Reconciled baseline**: Issue #82 is complete (merged in PR #90); stream and in-memory buffer tests are established alongside focused OS/CLI boundary tests.
- **Layered test placement**: Place pure unit and parser/serializer checks in package-local tests using injected `io.Reader`/`io.Writer`, `bytes.Buffer`, and `fsys.FS`. Retain focused real-filesystem and compiled-executable boundary tests where OS/CLI behavior matters; do not force every unit check through the CLI harness.
- **Avoid global state**: Do not mutate process globals (`os.Stdin`, `os.Stdout`, `os.Stderr`, working directory, global loggers) or create synthetic XDG directories in logic tests.
- **Descriptive `txtar` scenarios (#99)**: Use descriptive `txtar` archives whose preamble states scenario intent and expected behavior, with named fixture files, exact argv arrays (no shell splitting), explicit stdin, expected `stdout`/`stderr` (including explicit empty expectations), exit status, and expected output files. Never automatically bless changed error outputs or failing goldens.
- **Meaningful assertions**: Assert parsed round-trip structure, exact counts, error causes (`errors.Is`/`errors.As`), and output bytes rather than only checking that a fixture loads. Check all errors during synthetic fixture construction (e.g., tar/gzip builders).

## Engineering references & backlog coordination
- Selective standards guidance:
  - [Suggested Coding Standards](https://arran4.github.io/blog/post/2026/055-suggested-coding-standards-for-repositories-and-agents/)
  - [Txtar Patterns for Agents (v2)](https://arran4.github.io/blog/post/2026/018-txtar-patterns-for-agents-v2/)
  - [Scenarios as Executable Application State](https://arran4.github.io/blog/post/2026/046-scenarios-as-executable-application-state/)
  - [Large Go Tests Should Read Like Scenarios](https://arran4.github.io/blog/post/2026/051-large-go-tests-should-read-like-scenarios/)
  - [Hugo Book & GitHub Pages for Go Documentation](https://arran4.github.io/blog/post/2026/058-hugo-book-github-pages-for-go-documentation/)
  - [Optional Dependency Injection via Type-Switched Variadic Args](https://arran4.github.io/blog/post/2026/020-optional-dependency-injection-via-type-switched-variadic-args/)
- Coordinate related work with open repository issues (#56/#93, #91–#97, #99–#102, #48, #51, #85) and respect intentionally parked work (#70 explicit RFC 5545 `DURATION`, #98 `go-subcommand` migration). Do not modify external upstream repositories (`golang-ical`, `lookup`, `go-evaluator`, `go-subcommand`) from PIMTrace worktrees.
- Verify changes with `go test ./...`, `go vet ./...`, and binary builds (`./cmd/csvtrace`, `./cmd/icaltrace`, `./cmd/mailtrace`), and do not auto-merge PRs.
