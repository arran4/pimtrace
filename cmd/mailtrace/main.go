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
		InferInputType:         inferMailInputType,
		SupportedInputTypes:    mailSupportedInputTypes,
		NativeOutputPreference: mailNativeOutputPreference,
		SupportsOutputType:     shared.SupportsStandardOutputType,
		Progressor:             true,
	}
}

var mailSupportedInputTypes = []string{"mailfile", "mbox", "mboxgz", "mboxtar", "mboxtargz"}

func inferMailInputType(inputFile string) (string, error) {
	return shared.InferInputTypeByExtension(inputFile, []shared.ExtensionRule{
		{Suffix: ".mbox.tar.gz", InputType: "mboxtargz"},
		{Suffix: ".mbox.tgz", InputType: "mboxtargz"},
		{Suffix: ".mbox.tar", InputType: "mboxtar"},
		{Suffix: ".mbox.gz", InputType: "mboxgz"},
		{Suffix: ".mbox", InputType: "mbox"},
		{Suffix: ".eml", InputType: "mailfile"},
	}, mailSupportedInputTypes)
}

func mailNativeOutputPreference(inputType string) string {
	switch inputType {
	case "mailfile":
		return "mailfile"
	case "mbox", "mboxgz", "mboxtar", "mboxtargz":
		return "mbox"
	default:
		return "list"
	}
}

func main() {
	os.Exit(shared.Run(newConfig(os.Stdin, os.Stdout, os.Stderr, os.Args[1:], os.Args[0])))
}

func PrintQueryHelp(w io.Writer, parser string) {
	_, _ = fmt.Fprintln(w, "This tool is for helping you filter, query and summarize mail files in a comprehensible way")
	_, _ = fmt.Fprintln(w, "The usage is as follows:")
	_, _ = fmt.Fprintln(w, "\tmailtrace -input mail.mbox -output-type table $QUERY")
	_, _ = fmt.Fprintln(w, "\tmailtrace -parser basic -input mail.mbox -input-type mbox -output-type table $QUERY")
	_, _ = fmt.Fprintln(w, "By default -parser defaults to basic and -input-type is inferred from known extensions (.eml, .mbox, .mbox.gz, .mbox.tar, .mbox.tar.gz, .mbox.tgz); specify -input-type explicitly when reading stdin.")
	_, _ = fmt.Fprintln(w, "")
	switch parser {
	case "basic":
		_ = basic.PrintHelp(w, "mail")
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
