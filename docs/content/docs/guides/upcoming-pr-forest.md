---
title: "Upcoming Features (In Review)"
weight: 40
---

# Upcoming Features Overview

> **Status: In Review (PR Forest) — Not Yet Released on `main`**
>
> The capabilities summarized on this page are implemented across open pull requests currently under review and are **not yet available in released `main` builds**. Consult [Start Here]({{< relref "/docs/start-here" >}}) and the [CLI & Language Reference]({{< relref "/docs/reference" >}}) for currently released `main` behavior.

## Reliability, Input & Numeric Semantics

- **Best-Effort vs Strict Parsing (`-strict`, `-fail-on-partial`)**: Resilient Mbox and archive ingestion that skips malformed messages with structured source/record diagnostics on `stderr`, supports exit status `3` on partial results, and keeps I/O and decompression integrity failures fatal.
- **Duplicate Columns & Positional Access (`-column-policy`)**: Order-preserving duplicate CSV/projected columns with explicit `c.#1` positional addressing, `ErrAmbiguousColumn` safeguards, and `best-effort` / `rename` / `strict` policies.
- **Exact Decimal Aggregation**: Arbitrary-precision base-10 arithmetic with bounded exponents for `f.sum` and numeric comparisons without binary floating-point rounding drift.

## Output Formats & Pipeline Ergonomics

- **JSON, JSONL/NDJSON, and TSV Output**: Streaming `-output-type json`, `-output-type jsonl` (`ndjson`), and escaped single-line `-output-type tsv` outputs respecting duplicate column policies.
- **Multipart Email & Multi-Message Mbox Serialization**: Proper closing MIME boundaries and per-message Mbox serialization.
- **CLI Defaults & Output Negotiation**: Default `-parser basic`, automatic `-input-type` inference for named files, and deterministic default `-output-type` negotiation based on input type and trailing operations (`into table`, `into summary`, `expand`, `into mbox`).

## iCalendar Fidelity & Nested Components

- **Generic Extension Components (`-include-generic`)**: Safe skipping with `-describe` discovery notices by default, plus explicit querying via `component`.
- **Nested Component Queries & `expand`**: Inspect `sub.VALARM` collections and expand child components (`expand sub.VALARM`) with `parent.*`, `child.*`, and `child_index`.
- **Native Calendar Round-Trip Fidelity**: Preserves original `VCALENDAR` properties, `VTIMEZONE` blocks, nested alarms, and passthrough extensions even across filtered or zero-row outputs.
