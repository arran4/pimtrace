package tabledata

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"pimtrace"
	"strings"
	"testing"
	"time"
)

type stubExactNum string

func (s stubExactNum) Type() pimtrace.Type         { return pimtrace.Float }
func (s stubExactNum) String() string            { return string(s) }
func (s stubExactNum) ExactNumber() string       { return string(s) }
func (s stubExactNum) Array() []pimtrace.Value   { return []pimtrace.Value{s} }
func (s stubExactNum) Time() *time.Time          { return nil }
func (s stubExactNum) Integer() *int             { return nil }
func (s stubExactNum) Equal(jv pimtrace.Value) bool { return s.String() == jv.String() }
func (s stubExactNum) Less(jv pimtrace.Value) bool  { return s.String() < jv.String() }
func (s stubExactNum) Elements() int             { return 1 }
func (s stubExactNum) Length() int               { return 1 }
func (s stubExactNum) Truthy() bool              { return true }
func (s stubExactNum) Float64() *float64         { return nil }

type jsonFailWriter struct{ err error }

func (w *jsonFailWriter) Write(p []byte) (int, error) { return 0, w.err }

type nthShortWriter struct {
	failOnCall int
	calls      int
}

func (w *nthShortWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.calls == w.failOnCall && len(p) > 0 {
		return len(p) - 1, nil
	}
	return len(p), nil
}

func TestWriteJSONAndJSONL(t *testing.T) {
	t.Run("preserves CSV strings, integers, exact decimals, arrays, nil, and duplicate keys", func(t *testing.T) {
		data := Data{
			&Row{
				ColumnNames: []string{"Name", "Amount", "Amount", "Amount_2", "Exact", "Tags", "Missing"},
				Row: []pimtrace.Value{
					pimtrace.SimpleStringValue("01"),
					pimtrace.SimpleIntegerValue(10),
					pimtrace.SimpleStringValue("20"),
					pimtrace.SimpleFloatValue(30.5),
					stubExactNum("0.3"),
					pimtrace.SimpleArrayValue{pimtrace.SimpleStringValue("a"), pimtrace.SimpleIntegerValue(2)},
					&pimtrace.SimpleNilValue{},
				},
			},
		}

		var buf bytes.Buffer
		if err := data.WriteJSONStream(&buf, "out.json"); err != nil {
			t.Fatalf("WriteJSONStream error: %v", err)
		}

		var arr []map[string]any
		dec := json.NewDecoder(bytes.NewReader(buf.Bytes()))
		dec.UseNumber()
		if err := dec.Decode(&arr); err != nil {
			t.Fatalf("Decode JSON array failed: %v\nRaw:\n%s", err, buf.String())
		}
		if len(arr) != 1 {
			t.Fatalf("expected 1 object, got %d", len(arr))
		}
		obj := arr[0]
		if obj["Name"] != "01" {
			t.Errorf("Name = %#v, want string \"01\"", obj["Name"])
		}
		if num, ok := obj["Amount"].(json.Number); !ok || num.String() != "10" {
			t.Errorf("Amount = %#v, want json.Number(10)", obj["Amount"])
		}
		if obj["Amount_3"] != "20" {
			t.Errorf("Amount_3 = %#v, want \"20\"", obj["Amount_3"])
		}
		if num, ok := obj["Amount_2"].(json.Number); !ok || num.String() != "30.5" {
			t.Errorf("Amount_2 = %#v, want 30.5", obj["Amount_2"])
		}
		if num, ok := obj["Exact"].(json.Number); !ok || num.String() != "0.3" {
			t.Errorf("Exact = %#v, want exact json.Number(0.3)", obj["Exact"])
		}
		if _, exists := obj["Missing"]; !exists || obj["Missing"] != nil {
			t.Errorf("Missing = %#v, want explicit null", obj["Missing"])
		}
		tags, ok := obj["Tags"].([]any)
		if !ok || len(tags) != 2 || tags[0] != "a" {
			t.Errorf("Tags = %#v, want [\"a\", 2]", obj["Tags"])
		}

		// JSONL streaming output
		var lbuf bytes.Buffer
		if err := data.WriteJSONLStream(&lbuf, "out.jsonl"); err != nil {
			t.Fatalf("WriteJSONLStream error: %v", err)
		}
		lines := strings.Split(strings.TrimSpace(lbuf.String()), "\n")
		if len(lines) != 1 {
			t.Fatalf("expected 1 JSONL line, got %d: %q", len(lines), lbuf.String())
		}
		if !strings.Contains(lines[0], `"Name":"01"`) || !strings.Contains(lines[0], `"Exact":0.3`) {
			t.Errorf("unexpected JSONL line: %s", lines[0])
		}
	})

	t.Run("empty results", func(t *testing.T) {
		var buf bytes.Buffer
		if err := (Data{}).WriteJSONStream(&buf, "-"); err != nil {
			t.Fatal(err)
		}
		if buf.String() != "[]\n" {
			t.Errorf("empty JSON = %q, want []\\n", buf.String())
		}
		buf.Reset()
		if err := (Data{}).WriteJSONLStream(&buf, "-"); err != nil {
			t.Fatal(err)
		}
		if buf.Len() != 0 {
			t.Errorf("empty JSONL = %q, want empty", buf.String())
		}
	})

	t.Run("non-finite float and writer errors fail cleanly", func(t *testing.T) {
		bad := Data{
			&Row{
				ColumnNames: []string{"Val"},
				Row:         []pimtrace.Value{pimtrace.SimpleFloatValue(math.NaN())},
			},
		}
		var buf bytes.Buffer
		if err := bad.WriteJSONStream(&buf, "-"); err == nil {
			t.Errorf("expected error for NaN float in JSON")
		}

		good := Data{
			&Row{
				ColumnNames: []string{"Val"},
				Row:         []pimtrace.Value{pimtrace.SimpleIntegerValue(1)},
			},
		}
		wantErr := errors.New("write boom")
		if err := good.WriteJSONLStream(&jsonFailWriter{err: wantErr}, "-"); !errors.Is(err, wantErr) {
			t.Errorf("expected wantErr, got %v", err)
		}
		if err := good.WriteJSONLStream(&nthShortWriter{failOnCall: 1}, "-"); !errors.Is(err, io.ErrShortWrite) {
			t.Errorf("expected io.ErrShortWrite on JSONL row, got %v", err)
		}
		// Short writes on empty array, opening "[", row, and closing "]"
		if err := (Data{}).WriteJSONStream(&nthShortWriter{failOnCall: 1}, "-"); !errors.Is(err, io.ErrShortWrite) {
			t.Errorf("expected io.ErrShortWrite on empty JSON [], got %v", err)
		}
		for call := 1; call <= 3; call++ {
			if err := good.WriteJSONStream(&nthShortWriter{failOnCall: call}, "-"); !errors.Is(err, io.ErrShortWrite) {
				t.Errorf("call=%d expected io.ErrShortWrite on JSON stream, got %v", call, err)
			}
		}
	})

	t.Run("preserves strict collision policy during JSON serialization", func(t *testing.T) {
		dup := Data{
			&Row{
				ColumnNames:     []string{"Amt", "Amt"},
				CollisionPolicy: pimtrace.CollisionPolicyStrict,
				Row:             []pimtrace.Value{pimtrace.SimpleIntegerValue(1), pimtrace.SimpleIntegerValue(2)},
			},
		}
		var buf bytes.Buffer
		if err := dup.WriteJSONStream(&buf, "-"); !errors.Is(err, pimtrace.ErrDuplicateColumn) {
			t.Fatalf("expected ErrDuplicateColumn under strict policy, got %v", err)
		}
	})
}
