package maildata

import (
	"bytes"
	"errors"
	"github.com/emersion/go-message/mail"
	"io"
	"mime"
	"mime/multipart"
	netmail "net/mail"
	"net/textproto"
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

type stubPartBody struct {
	header textproto.MIMEHeader
	body   string
}

func (s *stubPartBody) Reader() io.Reader             { return strings.NewReader(s.body) }
func (s *stubPartBody) Header() textproto.MIMEHeader  { return s.header }
func (s *stubPartBody) FileName() string              { return "" }
func (s *stubPartBody) FormName() string              { return "" }

type failWriter struct {
	err error
}

func (w *failWriter) Write(p []byte) (int, error) {
	return 0, w.err
}

func TestWriteMailStream_Multipart(t *testing.T) {
	t.Run("valid multipart/alternative round-trips multiple typed parts and closing delimiter", func(t *testing.T) {
		h := mail.Header{}
		h.Set("From", "alice@example.com")
		h.Set("Subject", "Multipart Test")
		h.Set("Content-Type", `multipart/alternative; boundary="test-boundary-123"`)

		data := Data{
			&MailWithSource{
				MailHeader: h,
				MailBodies: []MailBody{
					&stubPartBody{
						header: textproto.MIMEHeader{"Content-Type": {"text/plain; charset=utf-8"}},
						body:   "Plain text payload",
					},
					&stubPartBody{
						header: textproto.MIMEHeader{"Content-Type": {"text/html; charset=utf-8"}},
						body:   "<p>HTML payload</p>",
					},
				},
			},
		}

		var buf bytes.Buffer
		if err := data.WriteMailStream(&buf, "multipart.eml"); err != nil {
			t.Fatalf("WriteMailStream returned unexpected error: %v", err)
		}

		raw := buf.String()
		if !strings.Contains(raw, "--test-boundary-123--") {
			t.Fatalf("expected terminal boundary delimiter in serialized output, got:\n%s", raw)
		}

		msg, err := netmail.ReadMessage(bytes.NewReader(buf.Bytes()))
		if err != nil {
			t.Fatalf("net/mail.ReadMessage failed: %v\nRaw:\n%s", err, raw)
		}
		mediaType, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
		if err != nil {
			t.Fatalf("ParseMediaType failed: %v", err)
		}
		if mediaType != "multipart/alternative" {
			t.Fatalf("mediaType = %q, want multipart/alternative", mediaType)
		}
		mr := multipart.NewReader(msg.Body, params["boundary"])

		var gotTypes []string
		var gotPayloads []string
		for {
			part, err := mr.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("NextPart failed: %v", err)
			}
			gotTypes = append(gotTypes, part.Header.Get("Content-Type"))
			b, err := io.ReadAll(part)
			if err != nil {
				t.Fatalf("ReadAll(part) failed: %v", err)
			}
			gotPayloads = append(gotPayloads, string(b))
		}

		if len(gotTypes) != 2 {
			t.Fatalf("expected 2 MIME parts, got %d (%v)", len(gotTypes), gotTypes)
		}
		if gotTypes[0] != "text/plain; charset=utf-8" || gotPayloads[0] != "Plain text payload" {
			t.Errorf("part 0 mismatch: type=%q payload=%q", gotTypes[0], gotPayloads[0])
		}
		if gotTypes[1] != "text/html; charset=utf-8" || gotPayloads[1] != "<p>HTML payload</p>" {
			t.Errorf("part 1 mismatch: type=%q payload=%q", gotTypes[1], gotPayloads[1])
		}
	})

	t.Run("missing or invalid boundary returns contextual error", func(t *testing.T) {
		for _, ct := range []string{
			`multipart/alternative`,
			`multipart/mixed; boundary=""`,
			`multipart/alternative; boundary="bad boundary with spaces!"`,
		} {
			h := mail.Header{}
			h.Set("Content-Type", ct)
			data := Data{&MailWithSource{MailHeader: h}}
			var buf bytes.Buffer
			err := data.WriteMailStream(&buf, "bad.eml")
			if err == nil {
				t.Errorf("Content-Type %q: expected boundary error, got nil", ct)
				continue
			}
			if !strings.Contains(err.Error(), "multipart boundary error") {
				t.Errorf("Content-Type %q: expected contextual boundary error, got: %v", ct, err)
			}
		}
	})

	t.Run("writer failure propagates", func(t *testing.T) {
		h := mail.Header{}
		h.Set("Content-Type", `multipart/alternative; boundary="ok-boundary"`)
		data := Data{
			&MailWithSource{
				MailHeader: h,
				MailBodies: []MailBody{&stubPartBody{body: "payload"}},
			},
		}
		wantErr := errors.New("disk write failed")
		err := data.WriteMailStream(&failWriter{err: wantErr}, "fail.eml")
		if !errors.Is(err, wantErr) {
			t.Fatalf("expected errors.Is(err, wantErr), got %v", err)
		}
	})
}

func TestWriteMBoxStream_MultipleMultipartMessages(t *testing.T) {
	makeMultipart := func(from, subject, boundary, textBody, htmlBody string, ts time.Time) *MailWithSource {
		h := mail.Header{}
		h.Set("From", from)
		h.Set("Subject", subject)
		h.SetDate(ts)
		h.Set("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
		return &MailWithSource{
			MailHeader: h,
			MailBodies: []MailBody{
				&stubPartBody{
					header: textproto.MIMEHeader{"Content-Type": {"text/plain; charset=utf-8"}},
					body:   textBody,
				},
				&stubPartBody{
					header: textproto.MIMEHeader{"Content-Type": {"text/html; charset=utf-8"}},
					body:   htmlBody,
				},
			},
		}
	}

	t0 := time.Date(2025, 2, 3, 12, 0, 0, 0, time.UTC)
	data := Data{
		makeMultipart("Alice <alice@example.com>", "Multipart One", "mbox-bound-1", "Plain one", "<p>HTML one</p>", t0),
		makeMultipart("Bob <bob@example.com>", "Multipart Two", "mbox-bound-2", "Plain two", "<p>HTML two</p>", t0.Add(time.Hour)),
	}

	var buf bytes.Buffer
	if err := data.WriteMBoxStream(&buf, "multipart.mbox"); err != nil {
		t.Fatalf("WriteMBoxStream failed: %v", err)
	}

	raw := buf.String()
	for _, wantDelim := range []string{"--mbox-bound-1--", "--mbox-bound-2--"} {
		if !strings.Contains(raw, wantDelim) {
			t.Fatalf("expected closing boundary %q in output:\n%s", wantDelim, raw)
		}
	}

	parsed, err := ReadMBoxStream(bytes.NewReader(buf.Bytes()), "mbox", "multipart.mbox")
	if err != nil {
		t.Fatalf("ReadMBoxStream parse-back failed: %v\nRaw:\n%s", err, raw)
	}
	if len(parsed) != 2 {
		t.Fatalf("expected 2 parsed messages, got %d\nRaw:\n%s", len(parsed), raw)
	}

	wantSubjects := []string{"Multipart One", "Multipart Two"}
	wantHTML := []string{"<p>HTML one</p>", "<p>HTML two</p>"}
	wantText := []string{"Plain one", "Plain two"}

	for i, msg := range parsed {
		if got := msg.MailHeader.Get("Subject"); got != wantSubjects[i] {
			t.Errorf("msg[%d] Subject = %q, want %q", i, got, wantSubjects[i])
		}
		htmlBytes, err := io.ReadAll(msg.MailBodies[0].Reader())
		if err != nil {
			t.Fatalf("msg[%d] reading HTML part: %v", i, err)
		}
		textBytes, err := io.ReadAll(msg.MailBodies[1].Reader())
		if err != nil {
			t.Fatalf("msg[%d] reading text part: %v", i, err)
		}
		if strings.TrimSpace(string(htmlBytes)) != wantHTML[i] {
			t.Errorf("msg[%d] HTML = %q, want %q", i, string(htmlBytes), wantHTML[i])
		}
		if strings.TrimSpace(string(textBytes)) != wantText[i] {
			t.Errorf("msg[%d] Text = %q, want %q", i, string(textBytes), wantText[i])
		}
	}
}
