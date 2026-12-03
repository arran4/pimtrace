package groupdata

import (
	"io"
	"pimtrace"
	"pimtrace/dataformats/tabledata"
)

var _ pimtrace.JSONOutputCapable = (*Data)(nil)

func (d Data) WriteCSVFile(fName string) error {
	return pimtrace.WriteFileWrapper("CSV", fName, d.WriteCSVStream)
}

func (d Data) WriteCSVStream(f io.Writer, fName string) error {
	return tabledata.WriteCsv(d, f)
}

func (d Data) WriteTableFile(fName string) error {
	return pimtrace.WriteFileWrapper("Table", fName, d.WriteTableStream)
}

func (d Data) WriteTableStream(f io.Writer, fName string) error {
	tabledata.WriteTable(d, f)
	return nil
}

func (d Data) WriteJSONFile(fName string) error {
	return pimtrace.WriteFileWrapper("JSON", fName, d.WriteJSONStream)
}

func (d Data) WriteJSONStream(f io.Writer, fName string) error {
	return writeGroupJSON(d, f, false)
}

func (d Data) WriteJSONLFile(fName string) error {
	return pimtrace.WriteFileWrapper("JSONL", fName, d.WriteJSONLStream)
}

func (d Data) WriteJSONLStream(f io.Writer, fName string) error {
	return writeGroupJSON(d, f, true)
}

func writeGroupJSON(d Data, f io.Writer, jsonLines bool) error {
	if len(d) == 0 {
		return tabledata.WriteJSONRows(nil, nil, f, jsonLines)
	}
	cols := d[0].HeadersStringArray()
	rows := make([][]pimtrace.Value, len(d))
	for i, r := range d {
		rows[i] = r.Row
	}
	return tabledata.WriteJSONRows(cols, rows, f, jsonLines)
}
