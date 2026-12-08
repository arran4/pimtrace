package main

import (
	"fmt"
	"io"
	"os"
	"pimtrace"
	"pimtrace/argparsers/basic"
	"pimtrace/cmd/shared"
	"pimtrace/dataformats"
	"pimtrace/funcs"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func newConfig(stdin io.Reader, stdout, stderr io.Writer, args []string, name string) *shared.Config {
	return &shared.Config{
		Stdout:         stdout,
		Stderr:         stderr,
		Stdin:          stdin,
		Args:           args,
		Name:           name,
		PrintQueryHelp: PrintQueryHelp,
		PrintVersion: func(w io.Writer) {
			_, _ = fmt.Fprintln(w, version, commit, date)
		},
		InputHandler: InputHandler,
		OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, stdout io.Writer) error {
			return OutputHandler(data, outputType, outputFile, stdout)
		},
		InferInputType:         inferICalInputType,
		SupportedInputTypes:    icalSupportedInputTypes,
		NativeOutputPreference: icalNativeOutputPreference,
		SupportsOutputType:     shared.SupportsStandardOutputType,
		IncludeGeneric:         true,
	}
}

var icalSupportedInputTypes = []string{"ical"}

func inferICalInputType(inputFile string) (string, error) {
	return shared.InferInputTypeByExtension(inputFile, []shared.ExtensionRule{
		{Suffix: ".ics", InputType: "ical"},
		{Suffix: ".ical", InputType: "ical"},
	}, icalSupportedInputTypes)
}

func icalNativeOutputPreference(inputType string) string {
	switch inputType {
	case "ical":
		return "ical"
	default:
		return "list"
	}
}

func main() {
	os.Exit(shared.Run(newConfig(os.Stdin, os.Stdout, os.Stderr, os.Args[1:], os.Args[0])))
}

func PrintQueryHelp(w io.Writer, parser string) {
	_, _ = fmt.Fprintln(w, "This tool is for helping you filter, query and summarize ical files in a comprehensible way")
	_, _ = fmt.Fprintln(w, "The usage is as follows:")
	_, _ = fmt.Fprintln(w, "\ticaltrace -input events.ics -output-type table $QUERY")
	_, _ = fmt.Fprintln(w, "\ticaltrace -parser basic -input events.ical -input-type ical -output-type table $QUERY")
	_, _ = fmt.Fprintln(w, "By default -parser defaults to basic and -input-type is inferred from known extensions (.ics, .ical); specify -input-type explicitly when reading stdin.")
	_, _ = fmt.Fprintln(w, "")
	switch parser {
	case "basic":
		_ = basic.PrintHelp(w, "ical")
	}
	_, _ = fmt.Fprintln(w, "A complete list of functions supported:")
	funcs.PrintFunctionList(w)
	_, _ = fmt.Fprintln(w, "")
	_, _ = fmt.Fprintln(w, "List of supported input types:")
	PrintInputHelp(w)
	_, _ = fmt.Fprintln(w, "")
	_, _ = fmt.Fprintln(w, "List of supported output types: (Must be supported based on query.)")
	dataformats.PrintOutputHelp(w, customOutputs)
	_, _ = fmt.Fprintln(w, "")
}
