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
	h.Set("From", "test@example.com")
	data := Data{
		&MailWithSource{
			MailHeader: h,
		},
	}
	var buf bytes.Buffer
	err := data.WriteMBoxStream(&buf, "file.mbox")
	// Expected to pass since we are testing output functionality, although it duplicates output on multi-messages (known bug)
	if err != nil {
		t.Fatalf("WriteMBoxStream returned error: %v", err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("From: test@example.com")) {
		t.Errorf("WriteMBoxStream output missing header, got: %s", buf.String())
	}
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
