---
title: "Query Mental Model"
weight: 21
---

# Query Mental Model

Every PIMTrace CLI invocation runs through a clean linear pipeline:

```text
Input Reader ──▶ filter ──▶ sort / limit ──▶ into table / into summary ──▶ Output Formatter
```

## 1. Record Model & Field Prefixes

Instead of learning different field-access rules for each file format, expressions use an explicit namespace prefix matching the record domain:

| Tool | Record Kind | Prefix | Example |
| :--- | :--- | :--- | :--- |
| `csvtrace` | Table row | `c.` / `column.` | `c.Amount` |
| `mailtrace` | Email message | `h.` / `header.` | `h.Subject` |
| `icaltrace` | Calendar component | `p.` / `property.` | `p.SUMMARY` |
| All tools | Function call | `f.` / `func.` | `f.year[p.DTSTART]` |
| All tools | String / numeric constant | Leading `.` | `.Food`, `.100` |

## 2. Discovering Fields Before Querying (`-describe`)

If you do not know the exact column headers, email headers, or iCalendar property names in an unfamiliar file, inspect it first with `-describe`:

```bash
csvtrace -input expenses.csv -input-type csv -describe
```

`-describe` samples up to the first 1000 records and outputs a table showing `Component`, `Name`, the exact `Expression` you can copy into queries, observed types, and match counts.

## 3. Native Export vs Projection

PIMTrace separates **filtering/sorting records** from **projecting rows into a table**:

- **Row-preserving operations (`filter`, `sort`, `limit`)**: Keep the native entry type (`MailWithSource`, `ICalWithSource`, CSV row). You can export back into `-output-type csv`, `-output-type mbox`, or `-output-type ical` without losing entry structure.
- **Projection (`into table ...`) and Aggregation (`into summary ... calculate ...`)**: Produce flat tabular rows suited for `-output-type table`, `-output-type csv`, `-output-type count`, or `-output-type plot.bar`. Once transformed into a generic table, format-specific outputs such as `mbox` or `ical` are no longer applicable.
