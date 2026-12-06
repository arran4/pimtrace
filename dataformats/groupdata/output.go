package groupdata

import (
	"io"
	"pimtrace"
	"pimtrace/dataformats/tabledata"
)

var _ pimtrace.JSONOutputCapable = (*Data)(nil)
var _ pimtrace.TSVOutputCapable = (*Data)(nil)

func (d Data) WriteTSVFile(fName string) error {
	return pimtrace.WriteFileWrapper("TSV", fName, d.WriteTSVStream)
}

func (d Data) WriteTSVStream(f io.Writer, fName string) error {
	return tabledata.WriteTsv(d, f)
}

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
		return tabledata.WriteJSONStreamRows(nil, 0, nil, f, jsonLines, pimtrace.CollisionPolicyBestEffort)
	}
	cols := d[0].HeadersStringArray()
	policy := d[0].CollisionPolicy
	return tabledata.WriteJSONStreamRows(cols, len(d), func(i int) []pimtrace.Value {
		return d[i].Row
	}, f, jsonLines, policy)
}
