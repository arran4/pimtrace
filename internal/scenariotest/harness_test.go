package scenariotest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunFile_ArgvBoundariesAndExpectedFiles(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "argv_and_output.txtar")
	archive := `Verify exact argv token preservation (spaces, empty tokens) and named output files.

-- args.json --
["--msg", "hello world", "", "--out", "${WORK}/out.txt"]
-- stdin --
stdin payload
-- files/input.txt --
file payload
-- stdout.golden --
arg[0]="--msg"
arg[1]="hello world"
arg[2]=""
-- stderr.golden --
-- expected_files/out.txt --
stdin=stdin payload
;file=file payload
`
	if err := os.WriteFile(archivePath, []byte(archive), 0644); err != nil {
		t.Fatal(err)
	}

	runner := func(stdin io.Reader, stdout, stderr io.Writer, args []string) int {
		if len(args) != 5 {
			_, _ = stderr.Write([]byte("unexpected arg count"))
			return 1
		}
		for i := 0; i < 3; i++ {
			_, _ = stdout.Write([]byte("arg[" + string(rune('0'+i)) + "]=\"" + args[i] + "\"\n"))
		}
		inBytes, err := io.ReadAll(stdin)
		if err != nil {
			_, _ = stderr.Write([]byte(err.Error()))
			return 1
		}
		outPath := args[4]
		fileBytes, err := os.ReadFile(filepath.Join(filepath.Dir(outPath), "input.txt"))
		if err != nil {
			_, _ = stderr.Write([]byte(err.Error()))
			return 1
		}
		content := "stdin=" + string(inBytes) + ";file=" + string(fileBytes)
		if err := os.WriteFile(outPath, []byte(content), 0644); err != nil {
			_, _ = stderr.Write([]byte(err.Error()))
			return 1
		}
		return 0
	}

	RunFile(t, archivePath, Options{InProc: runner})
}

func TestRunFile_GeneratedTarGzFixture(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "generated_targz.txtar")
	archive := `Verify generated_files creates deterministic tar.gz archives with checked errors.

-- meta.json --
{
  "mode": "inproc",
  "generated_files": [
    {
      "path": "bundle.tar.gz",
      "format": "targz",
      "entries": [
        {"name": "hello.txt", "source": "raw/hello.txt"}
      ]
    }
  ]
}
-- args.json --
["${WORK}/bundle.tar.gz"]
-- raw/hello.txt --
hello archive
-- stdout.golden --
hello.txt=hello archive
-- stderr.golden --
`
	if err := os.WriteFile(archivePath, []byte(archive), 0644); err != nil {
		t.Fatal(err)
	}

	runner := func(stdin io.Reader, stdout, stderr io.Writer, args []string) int {
		f, err := os.Open(args[0])
		if err != nil {
			_, _ = stderr.Write([]byte(err.Error()))
			return 1
		}
		defer func() { _ = f.Close() }()
		gr, err := gzip.NewReader(f)
		if err != nil {
			_, _ = stderr.Write([]byte(err.Error()))
			return 1
		}
		defer func() { _ = gr.Close() }()
		tr := tar.NewReader(gr)
		hdr, err := tr.Next()
		if err != nil {
			_, _ = stderr.Write([]byte(err.Error()))
			return 1
		}
		var buf bytes.Buffer
		if _, err := io.Copy(&buf, tr); err != nil {
			_, _ = stderr.Write([]byte(err.Error()))
			return 1
		}
		_, _ = stdout.Write([]byte(hdr.Name + "=" + strings.TrimSpace(buf.String()) + "\n"))
		return 0
	}

	RunFile(t, archivePath, Options{InProc: runner})
}
