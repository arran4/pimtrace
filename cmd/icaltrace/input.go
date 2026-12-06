package main

import (
	"fmt"
	_ "github.com/emersion/go-message/charset"
	"io"
	"os"
	"pimtrace"
	"pimtrace/dataformats"
	"pimtrace/dataformats/icaldata"
)

func InputHandler(inputType string, inputFile string, ops ...any) (pimtrace.Data, error) {
	var w io.Writer = os.Stdout
	var r io.Reader = os.Stdin
	for _, op := range ops {
		if o, ok := op.(io.Writer); ok {
			w = o
		}
		if o, ok := op.(io.Reader); ok {
			r = o
		}
	}
	ventry := []*icaldata.ICalWithSource{}
	collector := &icaldata.SourceMetadataCollector{}
	switch inputType {
	case "ical":
		switch inputFile {
		case "-":
			var passOps []any
			passOps = append(passOps, collector)
			for _, op := range ops {
				switch op.(type) {
				case pimtrace.IncludeGenericComponents, pimtrace.StrictGenericComponents, *pimtrace.DiagnosticCollector, pimtrace.SemanticStreamOption:
					passOps = append(passOps, op)
				}
			}
			nm, err := icaldata.ReadICalStream(r, inputType, inputFile, passOps...)
			if err != nil {
				return nil, err
			}
			ventry = append(ventry, nm...)
		default:
			readOps := append(append([]any(nil), ops...), collector)
			nm, err := dataformats.ReadFile(inputType, inputFile, icaldata.ReadICalStream, readOps...)
			if err != nil {
				return nil, err
			}
			ventry = append(ventry, nm...)
		}
	case "list":
		PrintInputHelp(w)
	default:
		return nil, fmt.Errorf("please specify an -input-type. got %s", inputType)
	}
	return &icaldata.CalendarData{
		Entries: ventry,
		Sources: collector.Sources,
	}, nil
}

func PrintInputHelp(w io.Writer) {
	_, _ = fmt.Fprintln(w, "input-types available: ")
	_, _ = fmt.Fprintf(w, " %-30s %s\n", "ical", "Read an iCal file or '-' for stdin")
	_, _ = fmt.Fprintf(w, " %-30s %s\n", "list", "This help text")
	_, _ = fmt.Fprintln(w)
}
