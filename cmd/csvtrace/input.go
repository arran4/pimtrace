package main

import (
	"fmt"
	_ "github.com/emersion/go-message/charset"
	"io"
	"os"
	"pimtrace"
	"pimtrace/dataformats"
	"pimtrace/dataformats/tabledata"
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
	var rows []*tabledata.Row
	switch inputType {
	case "csv":
		switch inputFile {
		case "-":
			nm, err := tabledata.ReadCSV(r, inputType, inputFile, ops...)
			if err != nil {
				return nil, err
			}
			rows = append(rows, nm...)
		default:
			nm, err := dataformats.ReadFile(inputType, inputFile, tabledata.ReadCSV, ops...)
			if err != nil {
				return nil, err
			}
			rows = append(rows, nm...)
		}
	case "list":
		PrintInputHelp(w)
	default:
		return nil, fmt.Errorf("please specify an -input-type. got %s", inputType)
	}
	return tabledata.Data(rows), nil
}

func PrintInputHelp(w io.Writer) {
	_, _ = fmt.Fprintln(w, "input-types available: ")
	_, _ = fmt.Fprintf(w, " %-30s %s\n", "csv", "Read a CSV file")
	_, _ = fmt.Fprintf(w, " %-30s %s\n", "list", "This help text")
	_, _ = fmt.Fprintln(w)
}
