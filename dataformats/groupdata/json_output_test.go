package groupdata

import (
	"bytes"
	"encoding/json"
	"pimtrace"
	"pimtrace/dataformats/tabledata"
	"strings"
	"testing"
)

func TestGroupData_WriteJSON_ExcludesContents(t *testing.T) {
	data := Data{
		&Row{
			ColumnNames: []string{"Category", "sum-Amount"},
			Row:         []pimtrace.Value{pimtrace.SimpleStringValue("Food"), pimtrace.SimpleIntegerValue(150)},
			Contents: tabledata.Data{
				&tabledata.Row{
					ColumnNames: []string{"Secret"},
					Row:         []pimtrace.Value{pimtrace.SimpleStringValue("private-detail")},
				},
			},
		},
	}

	var buf bytes.Buffer
	if err := data.WriteJSONStream(&buf, "summary.json"); err != nil {
		t.Fatalf("WriteJSONStream: %v", err)
	}
	if strings.Contains(buf.String(), "Contents") || strings.Contains(buf.String(), "private-detail") {
		t.Fatalf("JSON summary leaked internal Contents: %s", buf.String())
	}

	var rows []map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rows); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if len(rows) != 1 || rows[0]["Category"] != "Food" || rows[0]["sum-Amount"] != float64(150) {
		t.Errorf("unexpected JSON summary rows: %#v", rows)
	}
}
