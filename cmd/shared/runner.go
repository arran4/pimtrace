package shared

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"pimtrace"
	"pimtrace/argparsers/basic"
	"pimtrace/ast"
	"pimtrace/dataformats"
	"pimtrace/funcs"

	"github.com/arran4/go-evaluator"
)

type Config struct {
	Stdout io.Writer
	Stderr io.Writer
	Stdin  io.Reader

	Args []string

	Name string

	PrintQueryHelp         func(w io.Writer, parser string)
	PrintVersion           func(w io.Writer)
	InputHandler           func(inputType string, inputFile string, ops ...any) (pimtrace.Data, error)
	OutputHandler          func(data pimtrace.Data, outputType string, outputFile string, stdout io.Writer) error
	InferInputType         func(inputFile string) (string, error)
	SupportedInputTypes    []string
	NativeOutputPreference func(inputType string) string
	SupportsOutputType     func(data pimtrace.Data, outputType string) bool

	Progressor     bool
	IncludeGeneric bool
}

func Run(c *Config) int {
	if c.Stdout == nil {
		c.Stdout = os.Stdout
	}
	if c.Stderr == nil {
		c.Stderr = os.Stderr
	}
	if c.Stdin == nil {
		c.Stdin = os.Stdin
	}

	f := flag.NewFlagSet(c.Name, flag.ContinueOnError)
	f.SetOutput(c.Stderr)

	var (
		inputType    = f.String("input-type", "list", "The input type (inferred from known file extensions; required for stdin)")
		inputFile    = f.String("input", "-", "Input file or - for stdin")
		outputType   = f.String("output-type", "list", "The output type (negotiated from input and query when omitted; falls back to list)")
		outputFile   = f.String("output", "-", "Output file or - for stdout")
		parser       = f.String("parser", "basic", "Select the query parser (defaults to `basic`, currently the only supported parser)")
		columnPolicy = f.String("column-policy", string(pimtrace.CollisionPolicyBestEffort), "Duplicate column policy: best-effort, strict, or rename")
		versionFlag  = f.Bool("version", false, "Prints the version")
		helpFlag     = f.Bool("help", false, "Prints help")
		describeFlag   = f.Bool("describe", false, "Discovers and describes the available schema/fields")
		strictFlag     = f.Bool("strict", false, "Fail on unreadable records (strict mode)")
		failOnPartial  = f.Bool("fail-on-partial", false, "Exit with non-zero status if any records were skipped")
		progress       *bool
		includeGeneric *bool
	)

	if c.Progressor {
		progress = f.Bool("progress", false, "Report progress")
	}
	if c.IncludeGeneric {
		includeGeneric = f.Bool("include-generic", false, "Include non-standard/extension components (e.g. X-*) in query results")
	}

	printUsage := func(w io.Writer) {
		_, _ = fmt.Fprintln(w, "Usage: ", c.Name, "[Flags]", "[Query]")
		f.SetOutput(w)
		f.PrintDefaults()
		if c.PrintQueryHelp != nil {
			c.PrintQueryHelp(w, *parser)
		}
		_, _ = fmt.Fprintln(w, "\nFor complete documentation, see:")
		_, _ = fmt.Fprintln(w, "- Basic Language Reference: https://github.com/arran4/pimtrace/blob/main/docs/reference/basic_language.md")
		_, _ = fmt.Fprintln(w, "- Cookbook Examples: https://github.com/arran4/pimtrace/blob/main/docs/cookbook/cookbook.md")
		_, _ = fmt.Fprintln(w, "- Functions Reference: https://github.com/arran4/pimtrace/blob/main/functions.md")
		f.SetOutput(c.Stderr)
	}

	// flag package will call f.Usage on -h/--help and then return ErrHelp.
	// But it will also call it on parsing errors.
	// To prevent double printing and wrong streams, we set Usage to no-op during Parse
	// and handle the output explicitly afterwards.
	f.Usage = func() {}

	if err := f.Parse(c.Args); err != nil {
		if err == flag.ErrHelp {
			printUsage(c.Stdout)
			return 0
		}
		_, _ = fmt.Fprintf(c.Stderr, "Error parsing flags: %v\n", err)
		printUsage(c.Stderr)
		return 2
	}

	if *versionFlag {
		if c.PrintVersion != nil {
			c.PrintVersion(c.Stdout)
		}
		return 0
	}

	if *helpFlag {
		printUsage(c.Stdout)
		return 0
	}

	if len(c.Args) == 0 && !*describeFlag {
		_, _ = fmt.Fprintln(c.Stderr, "No query found")
		printUsage(c.Stderr)
		return 2
	}

	explicit := make(map[string]bool)
	f.Visit(func(fl *flag.Flag) {
		explicit[fl.Name] = true
	})

	resolvedInputType := *inputType
	if !explicit["input-type"] && c.InferInputType != nil {
		if *inputFile == "-" {
			if len(c.SupportedInputTypes) > 0 {
				_, _ = fmt.Fprintf(c.Stderr, "Error: -input-type is required when reading from stdin (-input -); specify -input-type explicitly (supported: %s)\n", strings.Join(c.SupportedInputTypes, ", "))
			} else {
				_, _ = fmt.Fprintln(c.Stderr, "Error: -input-type is required when reading from stdin (-input -); specify -input-type explicitly")
			}
			return 2
		}
		inferred, err := c.InferInputType(*inputFile)
		if err != nil {
			_, _ = fmt.Fprintf(c.Stderr, "Error: %s\n", err)
			return 2
		}
		resolvedInputType = inferred
	}

	// Since basic parser allows empty trailing tokens, we skip the secondary "f.NArg() == 0" check.
	// This also resolves a staticcheck SA9003 empty branch warning.

	policy, err := pimtrace.ParseCollisionPolicy(*columnPolicy)
	if err != nil {
		_, _ = fmt.Fprintf(c.Stderr, "Error parsing flags: %v\n", err)
		return 2
	}

	var iops []any
	iops = append(iops, struct{ io.Reader }{c.Stdin}) // Ensure stdin injected
	diag := &pimtrace.DiagnosticCollector{}
	iops = append(iops, diag, policy)

	if c.Progressor && progress != nil && *progress {
		iops = append(iops, "progressor")
	}
	if *strictFlag {
		iops = append(iops, dataformats.StrictMode(true))
	}
	if c.IncludeGeneric && includeGeneric != nil && *includeGeneric {
		iops = append(iops, pimtrace.IncludeGenericComponents(true))
	}

	var hasPartialResult bool

	data, err := c.InputHandler(resolvedInputType, *inputFile, iops...)
	if err != nil {
		var partial *pimtrace.PartialResultError
		if errors.As(err, &partial) {
			_, _ = fmt.Fprintf(c.Stderr, "Warning: %s\n", partial.Error())
			hasPartialResult = true
		} else {
			_, _ = fmt.Fprintf(c.Stderr, "Read Error: %s\n", err)
			return 1
		}
	}

	for _, notice := range diag.Notices {
		_, _ = fmt.Fprintf(c.Stderr, "Notice: %s\n", notice)
	}

	if *describeFlag {
		if err := dataformats.DescribeAndPrint(data, c.Stdout); err != nil {
			_, _ = fmt.Fprintf(c.Stderr, "Describe Error: %s\n", err)
			return 1
		}
		if err := dataformats.PrintDiscoveredComponents(diag.DiscoveredComponents, c.Stdout); err != nil {
			_, _ = fmt.Fprintf(c.Stderr, "Describe Error: %s\n", err)
			return 1
		}
		if hasPartialResult && *failOnPartial {
			return 3
		}
		return 0
	}

	var ops ast.Operation
	switch *parser {
	case "basic":
		ops, err = basic.ParseOperations(f.Args())
		if err != nil {
			_, _ = fmt.Fprintf(c.Stderr, "Parse Error: %s\n", err)
			return 2
		}
	default:
		_, _ = fmt.Fprintln(c.Stderr, "Please use -parser=basic parameter, as maybe one day a more advanced parser will be created")
		return 2
	}

	if ops != nil {
		ctx := &evaluator.Context{
			Functions: map[string]evaluator.Function{
				"year":  &funcs.YearAdapter{},
				"month": &funcs.MonthAdapter{},
				"as":    &funcs.AsAdapter{},
			},
			Variables: map[string]interface{}{
				ast.ColumnPolicyKey: policy,
			},
		}
		data, err = ops.Execute(data, ctx)
		if err != nil {
			_, _ = fmt.Fprintf(c.Stderr, "Execute Error: %s\n", err)
			return 1
		}
	}

	resolvedOutputType := ResolveOutputType(
		explicit["output-type"],
		*outputType,
		resolvedInputType,
		ops,
		data,
		c.NativeOutputPreference,
		c.SupportsOutputType,
		c.Stderr,
	)

	if c.OutputHandler != nil {
		if err := c.OutputHandler(data, resolvedOutputType, *outputFile, c.Stdout); err != nil {
			_, _ = fmt.Fprintf(c.Stderr, "Write Error: %s\n", err)
			return 1
		}
	}

	if hasPartialResult && *failOnPartial {
		return 3
	}

	return 0
}
