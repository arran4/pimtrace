---
title: "Shell Pipelines, Formats, and Errors"
weight: 23
---

# Shell Pipelines, Formats, and Errors

## Standard Streams Contract

- **`stdout`** is strictly reserved for query results (or explicit `-help` / `-version` / `-describe` output), making output safe for pipes into `awk`, `cut`, `grep`, or file redirection.
- **`stderr`** carries all diagnostics, progress indicators (`mailtrace -progress`), and errors.

## Explicit Input and Output Formats

Discover supported formats directly from any binary:

```bash
mailtrace -input-type list -output-type list filter .1 eq .1
```

Reading from standard input (`-input -`):

```bash
cat expenses.csv | csvtrace -input - -input-type csv -parser basic -output-type csv \
  filter c.Amount gt .20
```

## Exit Codes

| Exit Code | Meaning |
| :--- | :--- |
| `0` | Success (including `-help`, `-version`, `-describe`) |
| `1` | Runtime error (I/O failure, parse failure, execution or write failure) |
| `2` | Usage / syntax error (invalid flags, missing parser, invalid query) |

## Troubleshooting

- **Missing `-parser` / `input-type` on `main`**: If you see `Please use -parser=basic parameter` or format help text instead of query results, check that `-parser basic`, `-input-type <fmt>`, and `-output-type <fmt>` are supplied explicitly.
- **Numeric comparisons failing on missing/blank values**: Missing CSV or header values coerce safely in textual checks (`eq`, `contains`) but trigger coercion errors on `gt`/`lt`; pre-filter empty values when necessary.
- **Archive inputs in `mailtrace`**: Supported archive flags include `mboxgz`, `mboxtar`, and `mboxtargz`.
