package tabledata

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"pimtrace"
	"strconv"
)

var _ pimtrace.JSONOutputCapable = (*Data)(nil)

func (d Data) WriteJSONFile(fName string) error {
	return pimtrace.WriteFileWrapper("JSON", fName, d.WriteJSONStream)
}

func (d Data) WriteJSONStream(f io.Writer, fName string) error {
	return writeTableJSON(d, f, false)
}

func (d Data) WriteJSONLFile(fName string) error {
	return pimtrace.WriteFileWrapper("JSONL", fName, d.WriteJSONLStream)
}

func (d Data) WriteJSONLStream(f io.Writer, fName string) error {
	return writeTableJSON(d, f, true)
}

func writeTableJSON(d Data, f io.Writer, jsonLines bool) error {
	if len(d) == 0 {
		return WriteJSONRows(nil, nil, f, jsonLines)
	}
	cols := d[0].HeadersStringArray()
	rows := make([][]pimtrace.Value, len(d))
	for i, r := range d {
		rows[i] = r.Row
	}
	return WriteJSONRows(cols, rows, f, jsonLines)
}

// WriteJSONRows encodes ordered tabular rows as either a JSON array of objects
// or streaming newline-delimited JSON objects (JSONL/NDJSON), preserving column
// order and resolving duplicate column names deterministically without silent overwrite.
func WriteJSONRows(cols []string, rows [][]pimtrace.Value, f io.Writer, jsonLines bool) error {
	if len(rows) == 0 {
		if jsonLines {
			return nil
		}
		_, err := io.WriteString(f, "[]\n")
		return err
	}

	resolvedCols, err := pimtrace.ResolveColumnNames(cols, pimtrace.CollisionPolicyBestEffort)
	if err != nil {
		return err
	}

	if !jsonLines {
		if _, err := io.WriteString(f, "[\n"); err != nil {
			return err
		}
	}

	var buf bytes.Buffer
	for ri, row := range rows {
		buf.Reset()
		if !jsonLines {
			buf.WriteString("  ")
		}
		buf.WriteByte('{')
		for ci, colName := range resolvedCols {
			if ci > 0 {
				buf.WriteByte(',')
			}
			keyBytes, err := json.Marshal(colName)
			if err != nil {
				return fmt.Errorf("json key %q: %w", colName, err)
			}
			buf.Write(keyBytes)
			buf.WriteByte(':')
			var val pimtrace.Value
			if ci < len(row) {
				val = row[ci]
			}
			if err := writeJSONValue(&buf, val); err != nil {
				return fmt.Errorf("row %d column %q: %w", ri+1, colName, err)
			}
		}
		buf.WriteByte('}')
		if jsonLines {
			buf.WriteByte('\n')
		} else if ri < len(rows)-1 {
			buf.WriteString(",\n")
		} else {
			buf.WriteByte('\n')
		}
		if err := writeAll(f, buf.Bytes()); err != nil {
			return err
		}
	}

	if !jsonLines {
		if _, err := io.WriteString(f, "]\n"); err != nil {
			return err
		}
	}
	return nil
}

func writeAll(w io.Writer, b []byte) error {
	n, err := w.Write(b)
	if err != nil {
		return err
	}
	if n < len(b) {
		return io.ErrShortWrite
	}
	return nil
}

type exactNumberProvider interface {
	ExactNumber() string
}

func writeJSONValue(buf *bytes.Buffer, v pimtrace.Value) error {
	if v == nil || v.Type() == pimtrace.Nil {
		buf.WriteString("null")
		return nil
	}
	if _, isNil := v.(*pimtrace.SimpleNilValue); isNil {
		buf.WriteString("null")
		return nil
	}
	if enp, ok := v.(exactNumberProvider); ok {
		buf.WriteString(enp.ExactNumber())
		return nil
	}
	if jm, ok := v.(json.Marshaler); ok {
		b, err := jm.MarshalJSON()
		if err != nil {
			return err
		}
		buf.Write(b)
		return nil
	}
	switch tv := v.(type) {
	case pimtrace.SimpleIntegerValue:
		buf.WriteString(strconv.FormatInt(int64(tv), 10))
		return nil
	case pimtrace.SimpleFloatValue:
		f := float64(tv)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return fmt.Errorf("cannot encode non-finite float %v as JSON", f)
		}
		b, err := json.Marshal(f)
		if err != nil {
			return err
		}
		buf.Write(b)
		return nil
	case pimtrace.SimpleStringValue:
		b, err := json.Marshal(string(tv))
		if err != nil {
			return err
		}
		buf.Write(b)
		return nil
	case pimtrace.SimpleArrayValue:
		return writeJSONArray(buf, tv)
	default:
		if v.Type() == pimtrace.Array {
			return writeJSONArray(buf, v.Array())
		}
		b, err := json.Marshal(v.String())
		if err != nil {
			return err
		}
		buf.Write(b)
		return nil
	}
}

func writeJSONArray(buf *bytes.Buffer, items []pimtrace.Value) error {
	buf.WriteByte('[')
	for i, item := range items {
		if i > 0 {
			buf.WriteByte(',')
		}
		if err := writeJSONValue(buf, item); err != nil {
			return err
		}
	}
	buf.WriteByte(']')
	return nil
}
