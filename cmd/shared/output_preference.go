package shared

import (
	"fmt"
	"io"
	"pimtrace"
	"pimtrace/ast"
)

// ResolveOutputType determines the final output format for a CLI invocation:
//   - If -output-type was explicitly passed by the user, that choice always wins
//     (never falling back silently, even if unsupported or explicitly "list").
//   - Otherwise, start from NativeOutputPreference(resolvedInputType), apply the
//     last shape-changing operation's ast.PreferredOutputFormat(ops), validate against
//     the final data's output capabilities, and fall back to "list" (with a stderr
//     diagnostic notice when a non-empty preference cannot be represented).
func ResolveOutputType(
	explicit bool,
	explicitOutputType string,
	resolvedInputType string,
	ops ast.Operation,
	data pimtrace.Data,
	nativePrefFn func(string) string,
	supportsFn func(pimtrace.Data, string) bool,
	stderr io.Writer,
) string {
	if explicit {
		return explicitOutputType
	}

	pref := ""
	if nativePrefFn != nil {
		pref = nativePrefFn(resolvedInputType)
	}
	if opPref := ast.PreferredOutputFormat(ops); opPref != "" {
		pref = opPref
	}
	if pref == "" || pref == "list" {
		return "list"
	}
	if supportsFn != nil && !supportsFn(data, pref) {
		if stderr != nil {
			_, _ = fmt.Fprintf(stderr, "Notice: preferred output format %q is not supported for the final result; falling back to list\n", pref)
		}
		return "list"
	}
	return pref
}

// SupportsStandardOutputType checks whether data implements the output capability
// interface required by outputType.
func SupportsStandardOutputType(data pimtrace.Data, outputType string) bool {
	if data == nil {
		return outputType == "list"
	}
	switch outputType {
	case "list", "count":
		return true
	case "csv":
		_, ok := data.(pimtrace.CSVOutputCapable)
		return ok
	case "tsv":
		_, ok := data.(pimtrace.TSVOutputCapable)
		return ok
	case "table":
		_, ok := data.(pimtrace.TableOutputCapable)
		return ok
	case "json", "jsonl", "ndjson":
		_, ok := data.(pimtrace.JSONOutputCapable)
		return ok
	case "mailfile":
		_, ok := data.(pimtrace.MailFileOutputCapable)
		return ok
	case "mbox":
		_, ok := data.(pimtrace.MBoxOutputCapable)
		return ok
	case "ical":
		_, ok := data.(pimtrace.ICalFileOutputCapable)
		return ok
	default:
		return false
	}
}
