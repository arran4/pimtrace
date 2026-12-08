package maildata

import (
	"errors"
	"github.com/emersion/go-message/mail"
	"io"
	"testing"
)

type tableFailWriter struct{ err error }

func (w *tableFailWriter) Write(p []byte) (int, error) { return 0, w.err }

type tableShortWriter struct{}

func (w *tableShortWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	return len(p) - 1, nil
}

func TestMailData_WriteTableStream_ErrorPropagation(t *testing.T) {
	h := mail.Header{}
	h.Set("Subject", "Hello")
	data := Data{&MailWithSource{MailHeader: h}}

	wantErr := errors.New("mail table write failed")
	if err := data.WriteTableStream(&tableFailWriter{err: wantErr}, "mail.txt"); !errors.Is(err, wantErr) {
		t.Fatalf("expected wantErr, got %v", err)
	}
	if err := data.WriteTableStream(&tableShortWriter{}, "mail.txt"); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("expected io.ErrShortWrite, got %v", err)
	}
}
