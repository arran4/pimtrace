---
title: "Filtering, Sorting, and Aggregation"
weight: 22
---

# Filtering, Sorting, and Aggregation

## Filtering (`filter` and `where`)

`filter` excludes records that fail a boolean expression:

```bash
csvtrace -input expenses.csv -input-type csv -parser basic -output-type table \
  filter c.Amount gt .10 and not c.Category eq .Transport \
  into table c.Date c.Category c.Amount
```

- **Textual comparisons**: `eq`, `contains`, `icontains` compare string representations.
- **Numeric / chronological comparisons**: `gt`, `gte`, `lt`, `lte` coerce operands numerically or chronologically and return an explicit error on non-coercible values.
- **Grouping & precedence**: `not` binds tighter than `and`, which binds tighter than `or`. Override precedence with backslash-escaped or quoted parentheses (`\(` `\)`).

## Sorting and Limiting (`sort`, `limit`)

```bash
icaltrace -input calendar.ics -input-type ical -parser basic -output-type table \
  sort f.duration desc limit 5 into table p.SUMMARY f.duration
```

- `sort <expr> [asc|desc] ...` defaults to `asc`.
- `limit <N>` keeps the first `N` entries.

## Grouping and Summarizing (`into summary ... calculate ...`)

Group records and evaluate aggregate functions like `f.count` and `f.sum`:

```bash
csvtrace -input expenses.csv -input-type csv -parser basic -output-type csv \
  into summary c.Category calculate f.sum[c.Amount] \
  sort c.sum-Amount desc
```

Generated columns follow a predictable formula (such as `c.sum-Amount` or `c.count`). Rename computed columns cleanly with `f.as[expr,.Alias]`. See the generated [Functions Reference](https://github.com/arran4/pimtrace/blob/main/functions.md) for every built-in function.
