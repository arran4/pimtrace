package ast_test

import (
	"errors"
	"pimtrace"
	"pimtrace/ast"
	"pimtrace/dataformats"
	"pimtrace/dataformats/groupdata"
	"pimtrace/dataformats/icaldata"
	"pimtrace/dataformats/maildata"
	"pimtrace/dataformats/tabledata"
	"pimtrace/funcs"
	"strings"
	"testing"

	ics "github.com/arran4/golang-ical"
	"github.com/arran4/go-evaluator"
	"github.com/emersion/go-message/mail"
)

func TestLookupNavigation_Characterization(t *testing.T) {
	// 1. CSV row with normal & dot-containing literal header
	csvRows, err := tabledata.ReadCSV(strings.NewReader("Name,user.email\nAlice,alice@example.com\n"), "csv", "test.csv")
	if err != nil {
		t.Fatalf("ReadCSV: %v", err)
	}
	csvRow := csvRows[0]

	v, err := ast.EntryExpression("c.user.email").Execute(csvRow, &evaluator.Context{})
	if err != nil {
		t.Fatalf("Execute(c.user.email): %v", err)
	}
	if v.String() != "alice@example.com" {
		t.Errorf("c.user.email = %q, want alice@example.com", v.String())
	}

	// Quoted path with dot preserves literal key via CompileSimplePath
	vq, err := ast.EntryExpression(`c."user.email"`).Execute(csvRow, &evaluator.Context{})
	if err != nil {
		t.Fatalf("Execute(quoted path): %v", err)
	}
	if vq.String() != "alice@example.com" {
		t.Errorf(`c."user.email" = %q, want alice@example.com`, vq.String())
	}

	// Missing field returns ErrKeyNotFound via Execute
	_, err = ast.EntryExpression("c.NonExistent").Execute(csvRow, &evaluator.Context{})
	if !errors.Is(err, tabledata.ErrKeyNotFound) {
		t.Errorf("Execute(missing) err = %v, want ErrKeyNotFound", err)
	}

	// 2. Mail entry
	mh := mail.Header{}
	mh.Set("Subject", "Hello")
	mailEntry := &maildata.MailWithSource{MailHeader: mh}
	mv, err := ast.EntryExpression("h.Subject").Execute(mailEntry, &evaluator.Context{})
	if err != nil || mv.String() != "Hello" {
		t.Errorf("mail Execute(h.Subject) = %v, %v", mv, err)
	}

	// 3. iCal entry with repeated ATTENDEE properties
	ev := ics.NewEvent("e1")
	ev.SetSummary("Sync")
	ev.AddAttendee("mailto:alice@example.com")
	ev.AddAttendee("mailto:bob@example.com")
	icalEntry := &icaldata.ICalWithSource{
		Component:     ev,
		ComponentBase: &ev.ComponentBase,
		Header:        map[string]int{"UID": 0, "SUMMARY": 1, "ATTENDEE": 3},
	}
	iv, err := ast.EntryExpression("p.SUMMARY").Execute(icalEntry, &evaluator.Context{})
	if err != nil || iv.String() != "Sync" {
		t.Errorf("ical Execute(p.SUMMARY) = %v, %v", iv, err)
	}

	// Repeated property returns ordered collection and supports positive & negative indexing
	allAtt, err := ast.EntryExpression("p.ATTENDEE").Execute(icalEntry, &evaluator.Context{})
	if err != nil {
		t.Fatalf("Execute(p.ATTENDEE): %v", err)
	}
	if allAtt.Type() != pimtrace.Array || len(allAtt.Array()) != 2 {
		t.Fatalf("expected Array of 2 attendees, got %s len %d", allAtt.Type(), len(allAtt.Array()))
	}
	firstAtt, err := ast.EntryExpression("p.ATTENDEE[0]").Execute(icalEntry, &evaluator.Context{})
	if err != nil || firstAtt.String() != "mailto:alice@example.com" {
		t.Errorf("p.ATTENDEE[0] = %v, %v; want mailto:alice@example.com", firstAtt, err)
	}
	lastAtt, err := ast.EntryExpression("p.ATTENDEE[-1]").Execute(icalEntry, &evaluator.Context{})
	if err != nil || lastAtt.String() != "mailto:bob@example.com" {
		t.Errorf("p.ATTENDEE[-1] = %v, %v; want mailto:bob@example.com", lastAtt, err)
	}

	// Out-of-bounds index returns an error in both Execute and Evaluate
	if _, err := ast.EntryExpression("p.ATTENDEE[5]").Execute(icalEntry, &evaluator.Context{}); err == nil {
		t.Errorf("expected out-of-range error in Execute")
	}
	if _, err := ast.EntryExpression("p.ATTENDEE[5]").Evaluate(icalEntry); err == nil {
		t.Errorf("expected out-of-range error in Evaluate")
	}

	// 4. Group entry
	gr := &groupdata.Row{
		Headers:  map[string]int{"Name": 0},
		Row:      []pimtrace.Value{pimtrace.SimpleStringValue("Alice")},
		Contents: tabledata.Data{csvRow},
	}
	gv, err := ast.EntryExpression("c.Name").Execute(gr, &evaluator.Context{})
	if err != nil || gv.String() != "Alice" {
		t.Errorf("group Execute(c.Name) = %v, %v", gv, err)
	}
}

func TestLookupNavigation_UnifiedErrorsTypedNilAndOperations(t *testing.T) {
	t.Run("typed nil and true nil entries return errors instead of panicking in Execute and Evaluate", func(t *testing.T) {
		var typedNil *maildata.MailWithSource
		for _, entry := range []pimtrace.Entry{nil, typedNil} {
			if _, err := ast.EntryExpression("h.Subject").Execute(entry, &evaluator.Context{}); err == nil {
				t.Errorf("Execute(%T) expected nil-entry error", entry)
			}
			if _, err := ast.EntryExpression("h.Subject").Evaluate(entry); err == nil {
				t.Errorf("Evaluate(%T) expected nil-entry error", entry)
			}
		}
	})

	t.Run("malformed simple path errors consistently in Execute and Evaluate", func(t *testing.T) {
		rows, err := tabledata.ReadCSV(strings.NewReader("A\n1\n"), "csv", "a.csv")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ast.EntryExpression("c.A[bad]").Execute(rows[0], &evaluator.Context{}); err == nil {
			t.Errorf("Execute expected malformed path error")
		}
		if _, err := ast.EntryExpression("c.A[bad]").Evaluate(rows[0]); err == nil {
			t.Errorf("Evaluate expected malformed path error")
		}
	})

	t.Run("missing optional field evaluates as nil in filter without masking real errors", func(t *testing.T) {
		icsStr := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//EN
BEGIN:VEVENT
UID:e1
SUMMARY:With Room
LOCATION:Room A
ATTENDEE:mailto:a@example.com
ATTENDEE:mailto:b@example.com
END:VEVENT
BEGIN:VEVENT
UID:e2
SUMMARY:No Room
ATTENDEE:mailto:c@example.com
END:VEVENT
END:VCALENDAR`
		events, err := icaldata.ReadICalStream(strings.NewReader(icsStr), "ical", "cal.ics")
		if err != nil {
			t.Fatal(err)
		}
		data := icaldata.Data(events)

		// Filter using optional property p.LOCATION and repeated index p.ATTENDEE[0]
		q := &evaluator.Query{
			Expression: &evaluator.ComparisonExpression{
				Operation: "eq",
				LHS:       ast.EntryExpression("p.LOCATION"),
				RHS:       ast.ConstantExpression("Room A"),
			},
		}
		filtered, err := ast.Filter(data, q, &evaluator.Context{})
		if err != nil {
			t.Fatalf("Filter with optional property returned unexpected error: %v", err)
		}
		if filtered.Len() != 1 {
			t.Fatalf("expected 1 filtered event, got %d", filtered.Len())
		}

		// Project p.ATTENDEE[0] into table, sort, group, and describe
		proj := &ast.CompoundStatement{
			Statements: []ast.Operation{
				&ast.TableTransformer{
					Columns: []*ast.ColumnExpression{
						{Name: "Summary", Operation: ast.EntryExpression("p.SUMMARY")},
						{Name: "FirstAttendee", Operation: ast.EntryExpression("p.ATTENDEE[0]")},
					},
				},
				&ast.SortTransformer{
					Keys: []ast.SortKey{{Expression: ast.EntryExpression("c.Summary"), Direction: ast.Ascending}},
				},
			},
		}
		out, err := proj.Execute(filtered, &evaluator.Context{})
		if err != nil {
			t.Fatalf("proj.Execute: %v", err)
		}
		td := out.(tabledata.Data)
		gotAtt, err := td[0].Get("c.FirstAttendee")
		if err != nil || gotAtt.String() != "mailto:a@example.com" {
			t.Errorf("FirstAttendee = %v, %v", gotAtt, err)
		}

		// Describe uses unified lookup cleanly
		descs := dataformats.Describe(icaldata.Data(events), 10)
		if len(descs) == 0 {
			t.Errorf("expected field descriptions from Describe")
		}
	})

	t.Run("aggregation preserves lookup errors on nested path", func(t *testing.T) {
		rows, err := tabledata.ReadCSV(strings.NewReader("Cat,Amt\nx,10\n"), "csv", "a.csv")
		if err != nil {
			t.Fatal(err)
		}
		grp := &groupdata.Row{
			Headers:  map[string]int{"Cat": 0},
			Row:      []pimtrace.Value{pimtrace.SimpleStringValue("x")},
			Contents: tabledata.Data(rows),
		}
		sumFn := funcs.Sum[ast.ValueExpression]{}
		if _, err := sumFn.Run(grp, []ast.ValueExpression{ast.EntryExpression("c.Amt[bad]")}, &evaluator.Context{}); err == nil {
			t.Errorf("expected error from sum on malformed path")
		}
	})

	t.Run("duplicate column ErrAmbiguousColumn propagates through Execute, Evaluate, and Filter while positional and alias access succeed", func(t *testing.T) {
		rows, err := tabledata.ReadCSV(strings.NewReader("Amount,Amount\n10,20\n"), "csv", "dup.csv")
		if err != nil {
			t.Fatalf("ReadCSV: %v", err)
		}
		if _, err := ast.EntryExpression("c.Amount").Execute(rows[0], &evaluator.Context{}); !errors.Is(err, pimtrace.ErrAmbiguousColumn) {
			t.Errorf("Execute(c.Amount) err = %v, want ErrAmbiguousColumn", err)
		}
		if _, err := ast.EntryExpression("c.Amount").Evaluate(rows[0]); !errors.Is(err, pimtrace.ErrAmbiguousColumn) {
			t.Errorf("Evaluate(c.Amount) err = %v, want ErrAmbiguousColumn", err)
		}
		q := &evaluator.Query{
			Expression: &evaluator.ComparisonExpression{
				Operation: "eq",
				LHS:       ast.EntryExpression("c.Amount"),
				RHS:       ast.ConstantExpression("10"),
			},
		}
		if _, err := ast.Filter(tabledata.Data(rows), q, &evaluator.Context{}); !errors.Is(err, pimtrace.ErrAmbiguousColumn) {
			t.Errorf("Filter(c.Amount) err = %v, want ErrAmbiguousColumn", err)
		}
		v1, err := ast.EntryExpression("c.#1").Execute(rows[0], &evaluator.Context{})
		if err != nil || v1.String() != "10" {
			t.Errorf("Execute(c.#1) = %v, %v; want 10", v1, err)
		}
		v2, err := ast.EntryExpression("c.Amount_2").Evaluate(rows[0])
		if err != nil || v2.(pimtrace.Value).String() != "20" {
			t.Errorf("Evaluate(c.Amount_2) = %v, %v; want 20", v2, err)
		}
	})
}
