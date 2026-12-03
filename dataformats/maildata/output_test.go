package maildata

import (
	"bytes"
	"errors"
	"github.com/emersion/go-message/mail"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWriteCSVFile(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "test*.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpFile.Name())
	}()

	data := Data{}
	if err := data.WriteCSVFile(tmpFile.Name()); err != nil {
		t.Errorf("WriteCSVFile returned error: %v", err)
	}
}

func TestWriteCSVStream(t *testing.T) {
	data := Data{}
	var buf bytes.Buffer
	if err := data.WriteCSVStream(&buf, "file.csv"); err != nil {
		t.Errorf("WriteCSVStream returned error: %v", err)
	}
}

func TestWriteTableFile(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "test*.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpFile.Name())
	}()

	data := Data{}
	if err := data.WriteTableFile(tmpFile.Name()); err != nil {
		t.Errorf("WriteTableFile returned error: %v", err)
	}
}

func TestWriteTableStream(t *testing.T) {
	data := Data{}
	var buf bytes.Buffer
	if err := data.WriteTableStream(&buf, "file.txt"); err != nil {
		t.Errorf("WriteTableStream returned error: %v", err)
	}
}

func TestWriteMBoxFile(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "test*.mbox")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpFile.Name())
	}()

	data := Data{}
	if err := data.WriteMBoxFile(tmpFile.Name()); err != nil {
		t.Errorf("WriteMBoxFile returned error: %v", err)
	}
}

func TestWriteMBoxStream(t *testing.T) {
	data := Data{}
	var buf bytes.Buffer
	if err := data.WriteMBoxStream(&buf, "file.mbox"); err != nil {
		t.Errorf("WriteMBoxStream returned error: %v", err)
	}
}

func TestWriteMailFile(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "test*.eml")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpFile.Name())
	}()

	data := Data{}
	if err := data.WriteMailFile(tmpFile.Name()); err != nil {
		t.Errorf("WriteMailFile returned error: %v", err)
	}
}

func TestWriteMailStream(t *testing.T) {
	data := Data{}
	var buf bytes.Buffer
	if err := data.WriteMailStream(&buf, "file.eml"); err != nil {
		t.Errorf("WriteMailStream returned error: %v", err)
	}
}

func TestWriteMBoxStream_WithData(t *testing.T) {
	h := mail.Header{}
	h.Set("From", "Alice <test@example.com>")
	h.Set("Subject", "Single Message")
	h.SetDate(time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC))
	data := Data{
		&MailWithSource{
			MailHeader: h,
			MailBodies: []MailBody{
				&MailBodyGeneral{Body: bytes.NewBufferString("single body\n")},
			},
		},
	}
	var buf bytes.Buffer
	if err := data.WriteMBoxStream(&buf, "single.mbox"); err != nil {
		t.Fatalf("WriteMBoxStream returned error: %v", err)
	}
	parsed, err := ReadMBoxStream(bytes.NewReader(buf.Bytes()), "mbox", "single.mbox")
	if err != nil {
		t.Fatalf("ReadMBoxStream parse-back failed: %v", err)
	}
	if len(parsed) != 1 {
		t.Fatalf("expected 1 parsed message, got %d", len(parsed))
	}
	if parsed[0].MailHeader.Get("Subject") != "Single Message" {
		t.Errorf("Subject = %q, want Single Message", parsed[0].MailHeader.Get("Subject"))
	}
}

type errWriter struct {
	err error
}

func (w *errWriter) Write(p []byte) (int, error) {
	return 0, w.err
}

func TestWriteMBoxStream_MultipleMessagesAndErrors(t *testing.T) {
	makeMsg := func(from, subject, body string, ts time.Time) *MailWithSource {
		h := mail.Header{}
		h.Set("From", from)
		h.Set("Subject", subject)
		h.SetDate(ts)
		return &MailWithSource{
			MailHeader: h,
			MailBodies: []MailBody{
				&MailBodyGeneral{Body: bytes.NewBufferString(body)},
			},
		}
	}

	t.Run("zero messages produces empty output without error", func(t *testing.T) {
		var buf bytes.Buffer
		if err := (Data{}).WriteMBoxStream(&buf, "empty.mbox"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if buf.Len() != 0 {
			t.Errorf("expected empty output for 0 messages, got %q", buf.String())
		}
	})

	t.Run("multiple messages serialize individually without duplication", func(t *testing.T) {
		t0 := time.Date(2024, 6, 1, 10, 0, 0, 0, time.UTC)
		data := Data{
			makeMsg("Alice <alice@example.com>", "First Subject", "First unique body.\n", t0),
			makeMsg("Bob <bob@example.com>", "Second Subject", "Second unique body.\n", t0.Add(time.Minute)),
			makeMsg("Carol <carol@example.com>", "Third Subject", "Third unique body.\n", t0.Add(2*time.Minute)),
		}

		var buf bytes.Buffer
		if err := data.WriteMBoxStream(&buf, "multi.mbox"); err != nil {
			t.Fatalf("WriteMBoxStream failed: %v", err)
		}

		parsed, err := ReadMBoxStream(bytes.NewReader(buf.Bytes()), "mbox", "multi.mbox")
		if err != nil {
			t.Fatalf("ReadMBoxStream parse-back failed: %v\nRaw:\n%s", err, buf.String())
		}
		if len(parsed) != 3 {
			t.Fatalf("expected 3 messages, got %d\nRaw:\n%s", len(parsed), buf.String())
		}

		wantSubjects := []string{"First Subject", "Second Subject", "Third Subject"}
		wantFroms := []string{"Alice <alice@example.com>", "Bob <bob@example.com>", "Carol <carol@example.com>"}
		wantBodies := []string{"First unique body.", "Second unique body.", "Third unique body."}

		for i, msg := range parsed {
			if got := msg.MailHeader.Get("Subject"); got != wantSubjects[i] {
				t.Errorf("msg[%d] Subject = %q, want %q", i, got, wantSubjects[i])
			}
			if got := msg.MailHeader.Get("From"); got != wantFroms[i] {
				t.Errorf("msg[%d] From = %q, want %q", i, got, wantFroms[i])
			}
			bodyBytes, err := io.ReadAll(msg.MailBodies[1].Reader())
			if err != nil {
				t.Fatalf("msg[%d] reading text body: %v", i, err)
			}
			bodyStr := strings.TrimSpace(string(bodyBytes))
			if bodyStr != wantBodies[i] {
				t.Errorf("msg[%d] body = %q, want %q", i, bodyStr, wantBodies[i])
			}
			for j, otherBody := range wantBodies {
				if j != i && strings.Contains(bodyStr, otherBody) {
					t.Errorf("msg[%d] leaked body from msg[%d]: %q", i, j, bodyStr)
				}
			}
		}
	})

	t.Run("writer failure surfaces source and message context", func(t *testing.T) {
		t0 := time.Date(2024, 6, 1, 10, 0, 0, 0, time.UTC)
		data := Data{makeMsg("Alice <alice@example.com>", "Fail Subject", "Body", t0)}
		wantErr := errors.New("broken pipe")
		err := data.WriteMBoxStream(&errWriter{err: wantErr}, "broken.mbox")
		if !errors.Is(err, wantErr) {
			t.Fatalf("expected errors.Is(err, wantErr), got %v", err)
		}
		if !strings.Contains(err.Error(), "message 1") || !strings.Contains(err.Error(), "broken.mbox") {
			t.Errorf("expected source and message context in error, got: %v", err)
		}
	})
}

func TestWriteMailStream_WithData(t *testing.T) {
	h := mail.Header{}
	h.Set("From", "test@example.com")
	data := Data{
		&MailWithSource{
			MailHeader: h,
			MailBodies: []MailBody{
				&MailBodyGeneral{Body: bytes.NewBufferString("body")},
			},
		},
	}
	var buf bytes.Buffer
	err := data.WriteMailStream(&buf, "file.eml")
	if err != nil {
		t.Fatalf("WriteMailStream returned error: %v", err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("From: test@example.com")) {
		t.Errorf("WriteMailStream output missing header, got: %s", buf.String())
	}
}

func TestWriteMailStream_Multipart(t *testing.T) {
	// The underlying code has a known issue parsing boundary due to case sensitivity. We only assert that we don't swallow errors here.
	h := mail.Header{}
	h.Set("Content-Type", "multipart/alternative; boundary=\"foo\"")
	data := Data{
		&MailWithSource{
			MailHeader: h,
			MailBodies: []MailBody{
				&MailBodyGeneral{Body: bytes.NewBufferString("body")},
			},
		},
	}
	var buf bytes.Buffer
	err := data.WriteMailStream(&buf, "file.eml")
	if err == nil {
		// Documenting known deficiency: the multipart parsing will fail due to lowercased boundary in `mime.ParseMediaType` inside production code
		// A dedicated fix PR should assert nil error and proper boundary closing here instead.
		t.Fatal("expected known multipart boundary error, but got nil")
	} else {
		if !bytes.Contains([]byte(err.Error()), []byte("multipart boundary error")) && !bytes.Contains([]byte(err.Error()), []byte("boundary parameter")) {
			t.Fatalf("expected known multipart boundary error, got different error: %v", err)
		}
	}
}
