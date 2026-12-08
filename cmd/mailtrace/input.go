package main

import (
	"errors"
	"fmt"
	_ "github.com/emersion/go-message/charset"
	"io"
	"os"
	"pimtrace"
	"pimtrace/dataformats"
	"pimtrace/dataformats/maildata"
)

func InputHandler(inputType string, inputFile string, ops ...any) (pimtrace.Data, error) {
	var out io.Writer = os.Stdout
	var r io.Reader = os.Stdin
	for _, op := range ops {
		if w, ok := op.(io.Writer); ok && w != nil {
			out = w
		}
		if o, ok := op.(io.Reader); ok {
			r = o
		}
	}

	var mails []*maildata.MailWithSource
	var nm []*maildata.MailWithSource
	var err error
	switch inputType {
	case "mailfile":
		switch inputFile {
		case "-":
			nm, err = maildata.ReadMailStream(r, inputType, inputFile, dataformats.FilterSemanticOptions(ops)...)
		default:
			nm, err = dataformats.ReadFile(inputType, inputFile, maildata.ReadMailStream, ops...)
		}
	case "mboxgz":
		ops = append(ops, dataformats.Gzip)
		fallthrough
	case "mbox":
		switch inputFile {
		case "-":
			nm, err = maildata.ReadMBoxStream(r, inputType, inputFile, ops...)
		default:
			nm, err = dataformats.ReadFile(inputType, inputFile, maildata.ReadMBoxStream, ops...)
		}
	case "mboxtargz":
		ops = append(ops, dataformats.Gzip)
		fallthrough
	case "mboxtar":
		switch inputFile {
		case "-":
			nm, err = dataformats.ReadTarStream(r, inputType, inputFile, maildata.ReadMBoxStream, []string{"*.mbox"}, ops...)
		default:
			nm, err = dataformats.ReadTarFile(inputType, inputFile, maildata.ReadMBoxStream, []string{"*.mbox"}, ops...)
		}
	case "list":
		PrintInputHelp(out)
		return maildata.Data(mails), nil
	default:
		return nil, fmt.Errorf("please specify an -input-type. got %s", inputType)
	}

	if err != nil {
		var partial *pimtrace.PartialResultError
		if errors.As(err, &partial) {
			mails = append(mails, nm...)
			return maildata.Data(mails), err
		}
		return nil, err
	}
	mails = append(mails, nm...)
	return maildata.Data(mails), nil
}

func PrintInputHelp(w io.Writer) {
	_, _ = fmt.Fprintln(w, "input-types available: ")
	_, _ = fmt.Fprintf(w, " %-30s %s\n", "mailfile", "A single mail file")
	_, _ = fmt.Fprintf(w, " %-30s %s\n", "mbox", "Mbox file")
	_, _ = fmt.Fprintf(w, " %-30s %s\n", "mboxgz", "Gzipped Mbox file")
	_, _ = fmt.Fprintf(w, " %-30s %s\n", "mboxtar", "Tarred collection of Mbox file")
	_, _ = fmt.Fprintf(w, " %-30s %s\n", "mboxtargz", "Gzipped Tarred collection of Mbox file")
	_, _ = fmt.Fprintf(w, " %-30s %s\n", "list", "This help text")
	_, _ = fmt.Fprintln(w)
}
