---
title: "PIMTrace Documentation"
type: docs
bookToc: false
---

# PIMTrace

PIMTrace is a suite of Go command-line utilities for filtering, querying, summarizing, and transforming Personal Information Management (PIM) and structured data using a sentence-like query grammar:

- **`csvtrace`** — Query and summarize CSV files
- **`mailtrace`** — Inspect `.eml` messages, `.mbox` archives, and compressed `.mbox` containers
- **`icaltrace`** — Filter, inspect, and summarize iCalendar (`.ics` / `.ical`) schedules

## Jump In

- **[Start Here]({{< relref "/docs/start-here" >}})**: Build from source, create minimal fixtures, and run your first commands.
- **[Query Mental Model]({{< relref "/docs/guides/query-mental-model" >}})**: Pipelines, field discovery (`-describe`), and native export vs projection.
- **[Filtering & Projection]({{< relref "/docs/guides/filtering-and-projection" >}})**: Filters, boolean operators, sorting, limiting, grouping, and aggregation.
- **[Shell Pipelines & Formats]({{< relref "/docs/guides/shell-pipelines-and-formats" >}})**: Explicit input/output formats, standard streams, exit codes, and troubleshooting.
- **[Canonical References]({{< relref "/docs/reference" >}})**: Direct links to repository source references, generated `functions.md`, and GoDoc.
- **[Contributing & Testing]({{< relref "/docs/contributing" >}})**: Building, running unit/smoke tests, regenerating function docs, and local Hugo verification.

> **Version boundary note:** This portal documents behavior currently available on `main`. Features still open in review PRs (such as parser/extension defaults or additional output formats) are not described as already released.
