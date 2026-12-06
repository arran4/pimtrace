package maildata

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/emersion/go-mbox"
	"github.com/emersion/go-message/mail"
	"github.com/jhillyerd/enmime"
	"io"
	"pimtrace"
	"pimtrace/dataformats"
)

var ErrMissingRootHeader = errors.New("message missing root header")

func ReadMBoxStream(f io.Reader, fType string, fName string, ops ...any) (res []*MailWithSource, err error) {
	ff, closers, err := dataformats.ReaderStreamMapperOptionProcessor(f, ops)
	defer func() {
		for i := range closers {
			fc := closers[len(closers)-i-1]
			if cerr := fc.Close(); cerr != nil {
				var fatal bool
				fatal, err = dataformats.CombineCloserError(err, cerr, "closing ReaderStreamMapper")
				if fatal {
					res = nil
				}
			}
		}
	}()
	if err != nil {
		return nil, err
	}
	strict := dataformats.IsStrict(ops)

	mbr := mbox.NewReader(ff)
	var ms []*MailWithSource
	var skippedRecords []pimtrace.SkippedRecord
	ordinal := 0
	for {
		mr, nextErr := mbr.NextMessage()
		if nextErr != nil && !errors.Is(nextErr, io.EOF) {
			return nil, fmt.Errorf("reading message %d from Mbox %s: %w", ordinal+1, fName, nextErr)
		}
		if mr == nil {
			if len(skippedRecords) > 0 {
				return ms, &pimtrace.PartialResultError{
					Skipped: len(skippedRecords),
					Message: fmt.Sprintf("best-effort: skipped unreadable messages in %s", fName),
					Records: skippedRecords,
				}
			}
			return ms, nil
		}
		ordinal++
		mrms, readErr := ReadMailStream(mr, fType, fName)
		if readErr != nil {
			wrapped := fmt.Errorf("parsing message %d from Mbox %s: %w", ordinal, fName, readErr)
			if strict {
				return nil, wrapped
			}
			skippedRecords = append(skippedRecords, pimtrace.SkippedRecord{
				Source:  fName,
				Ordinal: ordinal,
				Err:     readErr,
			})
			continue
		}
		if len(mrms) == 0 {
			wrapped := fmt.Errorf("parsing message %d from Mbox %s: %w", ordinal, fName, ErrMissingRootHeader)
			if strict {
				return nil, wrapped
			}
			skippedRecords = append(skippedRecords, pimtrace.SkippedRecord{
				Source:  fName,
				Ordinal: ordinal,
				Err:     ErrMissingRootHeader,
			})
			continue
		}
		for _, m := range mrms {
			if m == nil {
				nilErr := errors.New("nil mail record produced")
				if strict {
					return nil, fmt.Errorf("parsing message %d from Mbox %s: %w", ordinal, fName, nilErr)
				}
				skippedRecords = append(skippedRecords, pimtrace.SkippedRecord{
					Source:  fName,
					Ordinal: ordinal,
					Err:     nilErr,
				})
				continue
			}
			ms = append(ms, m)
		}
	}
}

func ReadMailStream(f io.Reader, fType string, fName string, ops ...any) (res []*MailWithSource, err error) {
	ff, closers, err := dataformats.ReaderStreamMapperOptionProcessor(f, ops)
	defer func() {
		for i := range closers {
			fc := closers[len(closers)-i-1]
			if cerr := fc.Close(); cerr != nil {
				var fatal bool
				fatal, err = dataformats.CombineCloserError(err, cerr, "closing ReaderStreamMapper")
				if fatal {
					res = nil
				}
			}
		}
	}()
	if err != nil {
		return nil, err
	}
	msg, err := enmime.ReadEnvelope(ff)
	if err != nil {
		return nil, fmt.Errorf("reading message: %w", err)
	}
	if msg == nil || msg.Root == nil || len(msg.Root.Header) == 0 {
		return nil, fmt.Errorf("reading message %s: %w", fName, ErrMissingRootHeader)
	}
	mws := &MailWithSource{
		SourceFile: fName,
		SourceType: fType,
		MailHeader: mail.HeaderFromMap(msg.Root.Header),
	}
	mws.MailBodies = []MailBody{
		&MailBodyGeneral{
			Body:    bytes.NewBufferString(msg.HTML),
			Message: mws,
		}, &MailBodyGeneral{
			Body:    bytes.NewBufferString(msg.Text),
			Message: mws,
		},
	}

	return []*MailWithSource{mws}, nil

}
