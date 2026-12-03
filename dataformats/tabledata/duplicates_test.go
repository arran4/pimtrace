package tabledata

import (
	"bytes"
	"encoding/csv"
	"errors"
	"pimtrace"
	"reflect"
	"strings"
	"testing"
)

func TestDuplicateCSVColumns_PreserveAndResolve(t *testing.T) {
	csvInput := "Name,Amount,Amount,Amount_2\nAlice,10,20,30\nBob,40,50,60\n"

	t.Run("best-effort preserves raw headers, all values, and supports positional and alias access", func(t *testing.T) {
		rows, err := ReadCSV(strings.NewReader(csvInput), "csv", "dup.csv")
		if err != nil {
			t.Fatalf("ReadCSV failed: %v", err)
		}
		if len(rows) != 2 {
			t.Fatalf("expected 2 rows, got %d", len(rows))
		}
		wantRaw := []string{"Name", "Amount", "Amount", "Amount_2"}
		if got := rows[0].HeadersStringArray(); !reflect.DeepEqual(got, wantRaw) {
			t.Fatalf("HeadersStringArray() = %v, want %v", got, wantRaw)
		}

		// Positional access (1-based)
		for pos, want := range []string{"Alice", "10", "20", "30"} {
			v, err := rows[0].Get("c.#" + string(rune('0'+pos+1)))
			if err != nil {
				t.Fatalf("Get(c.#%d) error: %v", pos+1, err)
			}
			if v.String() != want {
				t.Errorf("c.#%d = %q, want %q", pos+1, v.String(), want)
			}
		}

		// Ambiguous raw name must error, never silently pick a column
		_, err = rows[0].Get("c.Amount")
		if !errors.Is(err, pimtrace.ErrAmbiguousColumn) {
			t.Fatalf("expected ErrAmbiguousColumn for c.Amount, got %v", err)
		}

		// Pre-existing Amount_2 resolves unambiguously to position 4 (value "30")
		v2, err := rows[0].Get("c.Amount_2")
		if err != nil {
			t.Fatalf("Get(c.Amount_2) error: %v", err)
		}
		if v2.String() != "30" {
			t.Errorf("c.Amount_2 = %q, want 30", v2.String())
		}

		// Resolved alias Amount_3 points to position 3 (value "20")
		v3, err := rows[0].Get("c.Amount_3")
		if err != nil {
			t.Fatalf("Get(c.Amount_3) error: %v", err)
		}
		if v3.String() != "20" {
			t.Errorf("c.Amount_3 = %q, want 20", v3.String())
		}

		// EffectiveColumnNames avoids suffix collision
		eff, err := rows[0].EffectiveColumnNames(pimtrace.CollisionPolicyBestEffort)
		if err != nil {
			t.Fatalf("EffectiveColumnNames error: %v", err)
		}
		wantEff := []string{"Name", "Amount", "Amount_3", "Amount_2"}
		if !reflect.DeepEqual(eff, wantEff) {
			t.Errorf("EffectiveColumnNames = %v, want %v", eff, wantEff)
		}

		// CSV round-trip preserves raw duplicate headers and all values
		var buf bytes.Buffer
		if err := Data(rows).WriteCSVStream(&buf, "-"); err != nil {
			t.Fatalf("WriteCSVStream error: %v", err)
		}
		recs, err := csv.NewReader(&buf).ReadAll()
		if err != nil {
			t.Fatalf("csv parse back error: %v", err)
		}
		wantCSV := [][]string{
			{"Name", "Amount", "Amount", "Amount_2"},
			{"Alice", "10", "20", "30"},
			{"Bob", "40", "50", "60"},
		}
		if !reflect.DeepEqual(recs, wantCSV) {
			t.Errorf("CSV output = %v, want %v", recs, wantCSV)
		}
	})

	t.Run("strict rejects duplicate headers", func(t *testing.T) {
		_, err := ReadCSV(strings.NewReader(csvInput), "csv", "dup.csv", pimtrace.CollisionPolicyStrict)
		if !errors.Is(err, pimtrace.ErrDuplicateColumn) {
			t.Fatalf("expected ErrDuplicateColumn under strict policy, got %v", err)
		}
	})
}
