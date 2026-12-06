package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"pimtrace"
	"pimtrace/cmd/shared"
	"strings"
	"testing"
)

func makeMboxTarGz(t *testing.T, members map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "archive.mbox.tar.gz")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	for name, content := range members {
		hdr := &tar.Header{
			Name: name,
			Mode: 0644,
			Size: int64(len(content)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCLI_PartialResultsAndStrictModes(t *testing.T) {
	validMalformedValid := "" +
		"From one@example.com Wed Jun 19 12:00:00 2024\n" +
		"From: one@example.com\n" +
		"Subject: Valid One\n\n" +
		"Body one\n" +
		"From bad@example.com Wed Jun 19 12:01:00 2024\n" +
		"Subject: Broken Two\n" +
		"Content-Type: multipart/mixed; boundary=\"\"\n\n" +
		"Broken body\n" +
		"From three@example.com Wed Jun 19 12:02:00 2024\n" +
		"From: three@example.com\n" +
		"Subject: Valid Three\n\n" +
		"Body three\n"

	mboxPath := filepath.Join(t.TempDir(), "mixed.mbox")
	if err := os.WriteFile(mboxPath, []byte(validMalformedValid), 0644); err != nil {
		t.Fatal(err)
	}

	run := func(stdin string, args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		cfg := &shared.Config{
			Stdout:         &stdout,
			Stderr:         &stderr,
			Stdin:          strings.NewReader(stdin),
			Args:           args,
			Name:           "mailtrace",
			PrintQueryHelp: PrintQueryHelp,
			InputHandler:   InputHandler,
			OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, stdout io.Writer) error {
				return OutputHandler(data, outputType, outputFile, stdout)
			},
			Progressor:     true,
		}
		code := shared.Run(cfg)
		return code, stdout.String(), stderr.String()
	}

	t.Run("named file best-effort retains valid records, filters without panic, and warns on stderr", func(t *testing.T) {
		code, stdout, stderr := run("", "-parser", "basic", "-input", mboxPath, "-input-type", "mbox", "-output-type", "table", "filter", "h.Subject", "contains", ".Valid", "into", "table", "h.Subject")
		if code != 0 {
			t.Fatalf("expected exit 0, got %d (stderr: %s)", code, stderr)
		}
		if !strings.Contains(stdout, "Valid One") || !strings.Contains(stdout, "Valid Three") {
			t.Errorf("expected both valid records in stdout, got:\n%s", stdout)
		}
		if strings.Contains(stdout, "Broken Two") {
			t.Errorf("unexpected malformed record in stdout:\n%s", stdout)
		}
		if !strings.Contains(stderr, "Warning:") || !strings.Contains(stderr, "record 2") || !strings.Contains(stderr, mboxPath) {
			t.Errorf("expected structured warning with source and record 2 on stderr, got:\n%s", stderr)
		}
	})

	t.Run("named file -strict aborts with exit 1", func(t *testing.T) {
		code, stdout, stderr := run("", "-parser", "basic", "-input", mboxPath, "-input-type", "mbox", "-strict", "-output-type", "table", "into", "table", "h.Subject")
		if code != 1 {
			t.Fatalf("expected exit 1 in strict mode, got %d (stderr: %s)", code, stderr)
		}
		if stdout != "" {
			t.Errorf("expected empty stdout on strict failure, got:\n%s", stdout)
		}
		if !strings.Contains(stderr, "Read Error:") || !strings.Contains(stderr, "message 2") {
			t.Errorf("expected Read Error mentioning message 2 on stderr, got:\n%s", stderr)
		}
	})

	t.Run("stdin -fail-on-partial emits valid stdout and exits 3", func(t *testing.T) {
		code, stdout, stderr := run(validMalformedValid, "-parser", "basic", "-input", "-", "-input-type", "mbox", "-fail-on-partial", "-output-type", "table", "into", "table", "h.Subject")
		if code != 3 {
			t.Fatalf("expected exit 3 with -fail-on-partial, got %d (stderr: %s)", code, stderr)
		}
		if !strings.Contains(stdout, "Valid One") || !strings.Contains(stdout, "Valid Three") {
			t.Errorf("expected valid records in stdout, got:\n%s", stdout)
		}
		if !strings.Contains(stderr, "Warning:") {
			t.Errorf("expected warning on stderr, got:\n%s", stderr)
		}
	})

	t.Run("-describe with -fail-on-partial exits 3 after printing schema", func(t *testing.T) {
		code, stdout, stderr := run("", "-input", mboxPath, "-input-type", "mbox", "-describe", "-fail-on-partial")
		if code != 3 {
			t.Fatalf("expected exit 3 for -describe -fail-on-partial, got %d (stderr: %s)", code, stderr)
		}
		if !strings.Contains(stdout, "h.Subject") {
			t.Errorf("expected schema output on stdout, got:\n%s", stdout)
		}
		if !strings.Contains(stderr, "Warning:") {
			t.Errorf("expected warning on stderr, got:\n%s", stderr)
		}
	})

	t.Run("compressed mboxtargz best-effort and strict across multiple members", func(t *testing.T) {
		memberA := validMalformedValid
		memberB := "" +
			"From four@example.com Wed Jun 19 12:03:00 2024\n" +
			"From: four@example.com\n" +
			"Subject: Valid Four\n\n" +
			"Body four\n" +
			"From five@example.com Wed Jun 19 12:04:00 2024\n" +
			"Subject: Broken Five\n" +
			"Content-Type: multipart/mixed; boundary=\"\"\n\n" +
			"Broken five\n"
		tgzPath := makeMboxTarGz(t, map[string]string{
			"a.mbox": memberA,
			"b.mbox": memberB,
		})

		code, stdout, stderr := run("", "-parser", "basic", "-input", tgzPath, "-input-type", "mboxtargz", "-fail-on-partial", "-output-type", "table", "into", "table", "h.Subject")
		if code != 3 {
			t.Fatalf("expected exit 3 for mboxtargz -fail-on-partial, got %d (stderr: %s)", code, stderr)
		}
		for _, want := range []string{"Valid One", "Valid Three", "Valid Four"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("missing retained record %q in stdout:\n%s", want, stdout)
			}
		}
		if !strings.Contains(stderr, "a.mbox") || !strings.Contains(stderr, "b.mbox") || !strings.Contains(stderr, "skipped 2 records") {
			t.Errorf("expected both archive members and skipped count 2 in stderr, got:\n%s", stderr)
		}

		strictCode, strictOut, strictErr := run("", "-parser", "basic", "-input", tgzPath, "-input-type", "mboxtargz", "-strict", "-output-type", "table", "into", "table", "h.Subject")
		if strictCode != 1 {
			t.Fatalf("expected exit 1 for strict mboxtargz, got %d (stderr: %s)", strictCode, strictErr)
		}
		if strictOut != "" {
			t.Errorf("expected empty stdout on strict failure, got:\n%s", strictOut)
		}
	})

	t.Run("hard gzip/archive corruption stays fatal exit 1 even without -strict", func(t *testing.T) {
		corruptPath := filepath.Join(t.TempDir(), "corrupt.mbox.tar.gz")
		if err := os.WriteFile(corruptPath, []byte("not-gzip"), 0644); err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := run("", "-parser", "basic", "-input", corruptPath, "-input-type", "mboxtargz", "-output-type", "count")
		if code != 1 {
			t.Fatalf("expected exit 1 on corrupt archive, got %d (stderr: %s)", code, stderr)
		}
		if stdout != "" {
			t.Errorf("expected empty stdout, got:\n%s", stdout)
		}
		if !strings.Contains(stderr, "Read Error:") {
			t.Errorf("expected Read Error on stderr, got:\n%s", stderr)
		}
	})

	t.Run("corrupt gzip trailer after valid+malformed mboxtargz fails fatally exit 1 even with -fail-on-partial", func(t *testing.T) {
		tgzPath := makeMboxTarGz(t, map[string]string{
			"a.mbox": validMalformedValid,
		})
		raw, err := os.ReadFile(tgzPath)
		if err != nil {
			t.Fatal(err)
		}
		raw[len(raw)-6] ^= 0xFF
		if err := os.WriteFile(tgzPath, raw, 0644); err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := run("", "-parser", "basic", "-input", tgzPath, "-input-type", "mboxtargz", "-fail-on-partial", "-output-type", "table", "into", "table", "h.Subject")
		if code != 1 {
			t.Fatalf("expected exit 1 on corrupt gzip trailer, got %d (stdout=%q stderr=%q)", code, stdout, stderr)
		}
		if stdout != "" {
			t.Errorf("expected empty stdout on fatal decompression trailer failure, got:\n%s", stdout)
		}
		if !strings.Contains(stderr, "Read Error:") {
			t.Errorf("expected Read Error on stderr, got:\n%s", stderr)
		}
	})

	t.Run("standalone headerless mailfile fails fatally exit 1 instead of returning empty success", func(t *testing.T) {
		badEml := filepath.Join(t.TempDir(), "headerless.eml")
		if err := os.WriteFile(badEml, []byte("\nBody without RFC 5322 headers\n"), 0644); err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := run("", "-parser", "basic", "-input", badEml, "-input-type", "mailfile", "-output-type", "table", "into", "table", "h.Subject")
		if code != 1 {
			t.Fatalf("expected exit 1 on headerless mailfile, got %d (stdout=%q stderr=%q)", code, stdout, stderr)
		}
		if stdout != "" {
			t.Errorf("expected empty stdout on headerless mailfile error, got:\n%s", stdout)
		}
		if !strings.Contains(stderr, "Read Error:") || !strings.Contains(stderr, "missing root header") {
			t.Errorf("expected Read Error mentioning missing root header, got:\n%s", stderr)
		}
	})
}
