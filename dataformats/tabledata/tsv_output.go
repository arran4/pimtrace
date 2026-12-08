package tabledata

import (
	"bufio"
	"io"
	"pimtrace"
	"strings"
)

var _ pimtrace.TSVOutputCapable = (*Data)(nil)

func (d Data) WriteTSVFile(fName string) error {
	return pimtrace.WriteFileWrapper("TSV", fName, d.WriteTSVStream)
}

func (d Data) WriteTSVStream(f io.Writer, fName string) error {
	return WriteTsv(d, f)
}

var tsvReplacer = strings.NewReplacer(
	`\`, `\\`,
	"\t", `\t`,
	"\n", `\n`,
	"\r", `\r`,
)

// EscapeTSVField escapes backslashes, tabs, newlines, and carriage returns using
// reversible C-style escapes so each record occupies a single line for cut/awk pipelines.
func EscapeTSVField(s string) string {
	return tsvReplacer.Replace(s)
}

// WriteTsv serializes ordered tabular rows as tab-separated lines with checked
// write and flush errors, preserving raw ordered headers (including duplicates).
func WriteTsv[T pimtrace.HasStringArray](d []T, f io.Writer) error {
	bw := bufio.NewWriter(f)
	var headers []string
	for i, v := range d {
		if i == 0 {
			headers = v.HeadersStringArray()
			if err := writeTSVRecord(bw, headers); err != nil {
				return err
			}
		}
		if err := writeTSVRecord(bw, v.StringArray(headers)); err != nil {
			return err
		}
	}
	return bw.Flush()
}

func writeTSVRecord(w *bufio.Writer, fields []string) error {
	for i, field := range fields {
		if i > 0 {
			if err := w.WriteByte('\t'); err != nil {
				return err
			}
		}
		if _, err := w.WriteString(EscapeTSVField(field)); err != nil {
			return err
		}
	}
	return w.WriteByte('\n')
}
