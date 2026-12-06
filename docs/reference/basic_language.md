# Basic Query Language Reference

The "Basic" parser allows you to construct queries by chaining operations linearly. Each operation receives data from the previous one, similar to Unix pipelines.

## Operation Grammar

A query consists of one or more operations executed sequentially:

`<operation> <arguments> [ <operation> <arguments> ... ]`

### Supported Operations

#### `filter`
Excludes records that do not match the specified condition. `where` is supported as an alias for `and` continuation inside complex `filter` statements, but is not a standalone top-level operation.

**Syntax:** `filter <condition> [where <condition> ...]`

The `<condition>` is a boolean expression evaluating to true or false.

#### `into table`
Transforms the data into a tabular format, keeping only the specified columns.

**Syntax:** `into table <column_expr> [ <column_expr> ... ]`

#### `into summary`
Groups the incoming data by the specified columns and computes aggregate calculations using the `calculate` continuation.

**Syntax:** `into summary <group_by_expr> [ <group_by_expr> ... ] calculate <aggregate_expr> [ <aggregate_expr> ... ]`

#### `into mbox`
Writes the filtered records into a standard mbox file format (only applicable in `mailtrace`).

**Syntax:** `into mbox`

#### `sort`
Sorts the output rows based on one or more expressions. Each expression can optionally specify a direction.

**Syntax:** `sort <expression> [asc|desc] [ <expression> [asc|desc] ... ]`

The default sort direction is `asc` (ascending). Use `desc` for descending order.

*Note:* Data types determine sorting behavior. Uncoerced CSV string columns like `c.Amount` will sort lexically (e.g., 100, 120, 45, 50).

#### `limit`
Limits the number of output rows to the specified integer. The parser generally applies limits at the end of the query or after sorting, depending on standard operation flow.

**Syntax:** `limit <N>` (where N is a positive integer)

#### `expand`
Explicitly unnests a collection field (such as nested iCalendar subcomponents `sub.VALARM`) into one row per child element while preserving parent identity. Records with zero matching children emit zero rows. Default queries without `expand` keep parent records unflattened.

**Syntax:** `expand <collection_expr>`
**Namespaces inside expanded rows:**
*   `parent.<field>` : Accesses fields on the owning parent record (e.g., `parent.p.SUMMARY`, `parent.component`).
*   `child.<field>` : Accesses fields on the expanded child component (e.g., `child.p.ACTION`, `child.p.TRIGGER`, `child.p.TRIGGER.type`).
*   `child_index` : Zero-based index of the child within the parent's collection.

---

## Expressions

Expressions represent data points from the underlying records, transformed values, or literal constants.

### Field References
*   `c.<ColumnName>` : Refers to a CSV or general table column (e.g., `c.Amount`).
*   `h.<HeaderName>` : Refers to a Mail header field (e.g., `h.From`).
*   `p.<PropertyName>` : Refers to an iCalendar property (e.g., `p.DTSTART`).
*   `component` / `type` : Refers to the iCalendar component token (e.g., `VEVENT`, `VTODO`, or an `X-*` extension component when `-include-generic` is enabled in `icaltrace`).
*   `sub` / `sub.<TOKEN>` : Refers to ordered nested iCalendar subcomponents on an entry (e.g., `sub.VALARM`, `sub.VALARM.count`, `sub.VALARM[0].p.ACTION`, `sub.VALARM[-1].p.TRIGGER.type`). For `TRIGGER`, `.type` reports `relative` or `absolute`.

### Functions
Functions transform values or extract information. They are prefixed with `f.` and take arguments in brackets `[]` without spaces.
*   **Syntax:** `f.<function_name>[<arg1>,<arg2>]`
*   **Example:** `f.year[p.DTSTART]`

For a full list of available functions, see [functions.md](../../functions.md). Generated aggregate values (like `f.sum[c.Amount]`) produce columns named according to the formula, e.g., `c.sum-Amount`. Wait until output generation to reference them by these hyphenated names, or use `f.as[expr,name]` to rename.

### Literals
String and numeric constants must be prefixed with a dot (`.`).
*   **Example:** `.Meeting` or `.50`

---

## Filter Conditions & Operators

Filter conditions use comparison operators to evaluate data, and boolean operators to combine multiple conditions.

### Comparison Operators

| Operator | Description | Type Behavior |
| :--- | :--- | :--- |
| `eq` | Textual equality check. | Textual |
| `contains` | Case-sensitive substring check. | Textual |
| `icontains` | Case-insensitive substring check. | Textual |
| `gt` | Greater than. | Numeric or Date |
| `gte` | Greater than or equal to. | Numeric or Date |
| `lt` | Less than. | Numeric or Date |
| `lte` | Less than or equal to. | Numeric or Date |

### Typed Comparison & Coercion Rules

When using relational operators (`gt`, `gte`, `lt`, `lte`), PIMTrace performs typed numeric (integer/decimal) or chronological date comparisons.

*   Operands must successfully coerce to the expected type (number or date).
*   If an operand cannot be coerced (e.g., comparing text like "apple" or an empty string against a number), evaluation produces an explicit error, rather than silently falling back to a zero value or lexical ordering.
*   Textual operators (`eq`, `contains`, `icontains`) always compare values lexically as strings (e.g., `"01"` is not equal to `"1"` under `eq`).

### Null/Missing Field Behavior

When referring to a field (e.g., `c.MissingField` or `h.NonExistentHeader`) that does not exist in the record, it typically evaluates to an empty string `""`. However, applying numeric/date relational operators to a missing field will trigger a coercion error.

### Boolean Operators & Precedence

You can combine conditions using boolean operators.

*   **`not`**: Unary logical NOT. Binds most tightly.
*   **`and`**: Logical AND. Binds more tightly than `or`.
*   **`or`**: Logical OR. Binds least tightly.

**Precedence:** `not` > `and` > `or`.
For example, `A or B and C` is evaluated as `A or (B and C)`.

#### Grouping
Use parentheses `(` and `)` to override default precedence: `( A or B ) and C`.
*Note on Shell usage:* Unquoted parentheses trigger subshell syntax in Bash/Zsh. You must escape them with backslashes (e.g., `\(`, `\)`) or pass them quoted (e.g., `'('`, `')'`).

---

## Format Contracts & Limitations

### Input/Output Formats
PIMTrace separates **parsing/transforming** from **formatting**:
*   Operations such as `into table`, `into summary`, and `into mbox` declare the logical output shape and preferred output format (`table` or `mbox`).
*   Row-preserving operations (`filter`, `sort`, `limit`) inherit the active input/upstream preference regardless of result count.
*   When `-output-type` is omitted on the CLI, PIMTrace selects the operation's preferred format (or the input's native format for row-preserving queries), falling back to `list` with a `stderr` notice if unsupported by the final result type. Explicit `-output-type` always overrides negotiation without fallback.
*   **Default Behavior:** If `-input-type` or `-output-type` are omitted, the tools default to `list` mode, printing available formats and exiting.
*   **Explicit Typing Required:** You must explicitly provide values (e.g., `csv`, `mbox`, `table`, `plot.bar`) to actually parse input or format data.

### Duration
*   The `f.duration` function requires valid timing properties to exist on the record (e.g., `DTSTART` and `DTEND`, or `DTSTART` and `DUE`).
*   A standalone iCalendar `DURATION` property is currently rejected by the implementation.

## Execution Environment

### Standard Stream Contract

PIMTrace CLI tools (`csvtrace`, `mailtrace`, `icaltrace`) strictly adhere to standard stream decoupling:
*   **`stdout` (Standard Output):** Reserved exclusively for the actual query results, output formats (like `table` or `csv`), or explicit help/version output. Safe to pipe to downstream tools like `grep` or `jq`.
*   **`stderr` (Standard Error):** Used for all diagnostic messages, progress indicators, warnings, parse errors, and runtime errors.

### Error and Exit Behavior

*   **Exit Code 0**: Success (query executed successfully, or help/version requested).
*   **Exit Code 1**: Runtime errors (e.g., failed to read input file, filter evaluation coercion error, division by zero).
*   **Exit Code 2**: Usage errors (e.g., invalid command-line flags, invalid basic query syntax).

### Functions Reference
A full list of available functions is maintained in `functions.md` at the root of the repository.

To regenerate this file and ensure it matches the current source code capabilities, run:
```bash
go run ./cmd/docs/genfunctionmd
```
