// Package scenariotest provides a reusable descriptive txtar CLI scenario harness
// supporting both injected in-process execution and compiled-binary boundary checks.
package scenariotest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"
)

var updateGoldenFlag = flag.Bool("update-golden", false, "update passing exit-0 golden outputs in scenario txtar archives")

// InProcRunner executes a CLI invocation in-process using injected standard streams.
type InProcRunner func(stdin io.Reader, stdout, stderr io.Writer, args []string) int

// GeneratedFile describes a deterministic synthetic binary or compressed fixture
// generated from plain text entries inside the txtar archive with checked errors.
type GeneratedFile struct {
	Path    string                `json:"path"`
	Format  string                `json:"format"` // "gzip", "tar", "targz"
	Source  string                `json:"source,omitempty"`
	Entries []GeneratedTarEntry   `json:"entries,omitempty"`
}

// GeneratedTarEntry describes a single entry inside a generated tar or tar.gz fixture.
type GeneratedTarEntry struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Mode   int64  `json:"mode,omitempty"`
}

// Metadata holds optional explicit test controls when archive filenames alone are insufficient.
type Metadata struct {
	Tool           string          `json:"tool,omitempty"`
	Mode           string          `json:"mode,omitempty"` // "both" (default), "inproc", "exec"
	StdoutContains []string        `json:"stdout_contains,omitempty"`
	StderrContains []string        `json:"stderr_contains,omitempty"`
	GeneratedFiles []GeneratedFile `json:"generated_files,omitempty"`
	NoGoldenUpdate bool            `json:"no_golden_update,omitempty"`
}

// Options configures scenario discovery and execution for a CLI package.
type Options struct {
	Dir    string
	InProc InProcRunner
	Binary string
}

// BuildBinary compiles the package at pkgDir once into a temporary directory for exec boundary tests.
func BuildBinary(t testing.TB, pkgDir, name string) string {
	t.Helper()
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	binPath := filepath.Join(t.TempDir(), name+ext)
	cmd := exec.Command("go", "build", "-o", binPath, pkgDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s (%s): %v\n%s", name, pkgDir, err, out)
	}
	return binPath
}

// RunDir discovers all *.txtar scenarios in opts.Dir and runs each as a subtest.
func RunDir(t *testing.T, opts Options) {
	t.Helper()
	entries, err := os.ReadDir(opts.Dir)
	if err != nil {
		t.Fatalf("read scenario dir %s: %v", opts.Dir, err)
	}
	var paths []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".txtar") {
			continue
		}
		paths = append(paths, filepath.Join(opts.Dir, entry.Name()))
	}
	if len(paths) == 0 {
		t.Fatalf("no .txtar scenarios found in %s", opts.Dir)
	}
	for _, p := range paths {
		name := strings.TrimSuffix(filepath.Base(p), ".txtar")
		t.Run(name, func(t *testing.T) {
			RunFile(t, p, opts)
		})
	}
}

// RunFile executes a single descriptive txtar scenario archive.
func RunFile(t *testing.T, archivePath string, opts Options) {
	t.Helper()
	ar, err := txtar.ParseFile(archivePath)
	if err != nil {
		t.Fatalf("parse txtar %s: %v", archivePath, err)
	}
	description := strings.TrimSpace(string(ar.Comment))
	if description == "" {
		t.Fatalf("%s: scenario archive must include a descriptive preamble comment before the first file marker", archivePath)
	}
	t.Logf("Scenario: %s", description)

	files := make(map[string][]byte, len(ar.Files))
	for _, f := range ar.Files {
		if _, dup := files[f.Name]; dup {
			t.Fatalf("%s: duplicate archive member %q", archivePath, f.Name)
		}
		files[f.Name] = f.Data
	}

	rawArgs, ok := files["args.json"]
	if !ok {
		t.Fatalf("%s: missing required args.json (exact argv array)", archivePath)
	}
	var argv []string
	if err := json.Unmarshal(rawArgs, &argv); err != nil {
		t.Fatalf("%s: decode args.json: %v", archivePath, err)
	}

	var meta Metadata
	if rawMeta, hasMeta := files["meta.json"]; hasMeta {
		if err := json.Unmarshal(rawMeta, &meta); err != nil {
			t.Fatalf("%s: decode meta.json: %v", archivePath, err)
		}
	}
	mode := meta.Mode
	if mode == "" {
		switch {
		case opts.InProc != nil && opts.Binary != "":
			mode = "both"
		case opts.InProc != nil:
			mode = "inproc"
		case opts.Binary != "":
			mode = "exec"
		default:
			t.Fatalf("%s: neither InProc runner nor Binary provided", archivePath)
		}
	}

	expectedExit := 0
	if rawExit, hasExit := files["exit.txt"]; hasExit {
		expectedExit, err = strconv.Atoi(strings.TrimSpace(string(rawExit)))
		if err != nil {
			t.Fatalf("%s: invalid exit.txt %q: %v", archivePath, string(rawExit), err)
		}
	}

	stdinBytes := files["stdin"]

	runOne := func(t *testing.T, execMode string) {
		t.Helper()
		needsWorkDir := len(meta.GeneratedFiles) > 0
		for name := range files {
			if strings.HasPrefix(name, "files/") || strings.HasPrefix(name, "expected_files/") {
				needsWorkDir = true
				break
			}
		}
		if !needsWorkDir {
			for _, a := range argv {
				if strings.Contains(a, "${WORK}") {
					needsWorkDir = true
					break
				}
			}
		}

		var workDir string
		if needsWorkDir {
			workDir = t.TempDir()
			if err := materializeFiles(workDir, files, meta.GeneratedFiles); err != nil {
				t.Fatalf("%s: materialize fixtures: %v", archivePath, err)
			}
		}

		expandedArgs := make([]string, len(argv))
		for i, a := range argv {
			if workDir != "" {
				expandedArgs[i] = strings.ReplaceAll(a, "${WORK}", workDir)
			} else {
				expandedArgs[i] = a
			}
		}

		var stdoutBuf, stderrBuf bytes.Buffer
		var gotExit int
		switch execMode {
		case "inproc":
			if opts.InProc == nil {
				t.Fatalf("%s: inproc mode requested without InProc runner", archivePath)
			}
			gotExit = opts.InProc(bytes.NewReader(stdinBytes), &stdoutBuf, &stderrBuf, expandedArgs)
		case "exec":
			if opts.Binary == "" {
				t.Fatalf("%s: exec mode requested without Binary", archivePath)
			}
			cmd := exec.Command(opts.Binary, expandedArgs...)
			cmd.Stdin = bytes.NewReader(stdinBytes)
			cmd.Stdout = &stdoutBuf
			cmd.Stderr = &stderrBuf
			if workDir != "" {
				cmd.Dir = workDir
			}
			runErr := cmd.Run()
			if runErr != nil {
				var exitErr *exec.ExitError
				if errors.As(runErr, &exitErr) {
					gotExit = exitErr.ExitCode()
				} else {
					t.Fatalf("%s: exec %s: %v", archivePath, opts.Binary, runErr)
				}
			}
		default:
			t.Fatalf("%s: unsupported execution mode %q", archivePath, execMode)
		}

		if gotExit != expectedExit {
			t.Fatalf("%s [%s]: exit status = %d, want %d\nDescription: %s\nArgs: %q\nStdout:\n%s\nStderr:\n%s",
				archivePath, execMode, gotExit, expectedExit, description, expandedArgs, stdoutBuf.String(), stderrBuf.String())
		}

		gotStdout := normalizeOutput(stdoutBuf.String(), workDir, opts.Binary)
		gotStderr := normalizeOutput(stderrBuf.String(), workDir, opts.Binary)

		updateMode := shouldUpdateGolden() && !meta.NoGoldenUpdate && expectedExit == 0
		updated := false

		if expStdout, hasStdout := files["stdout.golden"]; hasStdout {
			want := string(expStdout)
			if gotStdout != want {
				if updateMode && execMode != "exec" || (updateMode && mode == "exec") {
					setArchiveFile(ar, "stdout.golden", []byte(gotStdout))
					updated = true
				} else if !updateMode {
					t.Errorf("%s [%s]: stdout mismatch\nDescription: %s\n--- want ---\n%s\n--- got ---\n%s",
						archivePath, execMode, description, want, gotStdout)
				}
			}
		} else if len(meta.StdoutContains) == 0 && gotStdout != "" {
			t.Errorf("%s [%s]: expected empty stdout (no stdout.golden), got:\n%s", archivePath, execMode, gotStdout)
		}

		if expStderr, hasStderr := files["stderr.golden"]; hasStderr {
			want := string(expStderr)
			if gotStderr != want {
				t.Errorf("%s [%s]: stderr mismatch\nDescription: %s\n--- want ---\n%s\n--- got ---\n%s",
					archivePath, execMode, description, want, gotStderr)
			}
		} else if len(meta.StderrContains) == 0 && gotStderr != "" {
			t.Errorf("%s [%s]: expected empty stderr (no stderr.golden), got:\n%s", archivePath, execMode, gotStderr)
		}

		for _, substr := range meta.StdoutContains {
			if !strings.Contains(gotStdout, substr) {
				t.Errorf("%s [%s]: stdout missing %q\nGot:\n%s", archivePath, execMode, substr, gotStdout)
			}
		}
		for _, substr := range meta.StderrContains {
			if !strings.Contains(gotStderr, substr) {
				t.Errorf("%s [%s]: stderr missing %q\nGot:\n%s", archivePath, execMode, substr, gotStderr)
			}
		}

		for name, wantBytes := range files {
			if !strings.HasPrefix(name, "expected_files/") {
				continue
			}
			rel := strings.TrimPrefix(name, "expected_files/")
			target, err := safeJoin(workDir, rel)
			if err != nil {
				t.Fatalf("%s: invalid expected_files path %q: %v", archivePath, name, err)
			}
			gotBytes, err := os.ReadFile(target)
			if err != nil {
				t.Errorf("%s [%s]: read expected output file %s: %v", archivePath, execMode, rel, err)
				continue
			}
			gotNorm := normalizeWorkDir(string(gotBytes), workDir)
			if gotNorm != string(wantBytes) {
				if updateMode && (execMode != "exec" || mode == "exec") {
					setArchiveFile(ar, name, []byte(gotNorm))
					updated = true
				} else if !updateMode {
					t.Errorf("%s [%s]: output file %s mismatch\n--- want ---\n%s\n--- got ---\n%s",
						archivePath, execMode, rel, string(wantBytes), gotNorm)
				}
			}
		}

		if updated {
			if err := os.WriteFile(archivePath, txtar.Format(ar), 0644); err != nil {
				t.Fatalf("%s: write updated golden archive: %v", archivePath, err)
			}
		}
	}

	switch mode {
	case "both":
		t.Run("inproc", func(t *testing.T) { runOne(t, "inproc") })
		t.Run("exec", func(t *testing.T) { runOne(t, "exec") })
	case "inproc", "exec":
		runOne(t, mode)
	default:
		t.Fatalf("%s: invalid mode %q in meta.json", archivePath, mode)
	}
}

func shouldUpdateGolden() bool {
	return *updateGoldenFlag || os.Getenv("PIMTRACE_UPDATE_GOLDEN") == "1"
}

func normalizeWorkDir(s, workDir string) string {
	if workDir == "" {
		return s
	}
	return strings.ReplaceAll(s, workDir, "${WORK}")
}

func normalizeOutput(s, workDir, binPath string) string {
	s = normalizeWorkDir(s, workDir)
	if binPath != "" {
		s = strings.ReplaceAll(s, binPath, filepath.Base(binPath))
	}
	return s
}

func setArchiveFile(ar *txtar.Archive, name string, data []byte) {
	for i := range ar.Files {
		if ar.Files[i].Name == name {
			ar.Files[i].Data = data
			return
		}
	}
	ar.Files = append(ar.Files, txtar.File{Name: name, Data: data})
}

func safeJoin(base, rel string) (string, error) {
	if filepath.IsAbs(rel) {
		return "", fmt.Errorf("absolute path not allowed: %s", rel)
	}
	cleaned := filepath.Clean(rel)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes workdir: %s", rel)
	}
	return filepath.Join(base, cleaned), nil
}

func materializeFiles(workDir string, files map[string][]byte, generated []GeneratedFile) error {
	for name, data := range files {
		if !strings.HasPrefix(name, "files/") {
			continue
		}
		rel := strings.TrimPrefix(name, "files/")
		dst, err := safeJoin(workDir, rel)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0644); err != nil {
			return err
		}
	}

	for _, gf := range generated {
		dst, err := safeJoin(workDir, gf.Path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return err
		}
		switch gf.Format {
		case "gzip":
			src, ok := files[gf.Source]
			if !ok {
				return fmt.Errorf("generated_files %s: missing source %q", gf.Path, gf.Source)
			}
			if err := writeGzipFile(dst, src); err != nil {
				return err
			}
		case "tar":
			if err := writeTarFile(dst, gf.Entries, files, false); err != nil {
				return err
			}
		case "targz":
			if err := writeTarFile(dst, gf.Entries, files, true); err != nil {
				return err
			}
		default:
			return fmt.Errorf("generated_files %s: unsupported format %q", gf.Path, gf.Format)
		}
	}
	return nil
}

func writeGzipFile(dst string, data []byte) (err error) {
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()
	gw := gzip.NewWriter(f)
	if _, err = gw.Write(data); err != nil {
		_ = gw.Close()
		return err
	}
	return gw.Close()
}

func writeTarFile(dst string, entries []GeneratedTarEntry, files map[string][]byte, gzipCompress bool) (err error) {
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()

	var w io.Writer = f
	var gw *gzip.Writer
	if gzipCompress {
		gw = gzip.NewWriter(f)
		w = gw
	}
	tw := tar.NewWriter(w)
	for _, entry := range entries {
		src, ok := files[entry.Source]
		if !ok {
			return fmt.Errorf("tar entry %s: missing source %q", entry.Name, entry.Source)
		}
		mode := entry.Mode
		if mode == 0 {
			mode = 0644
		}
		hdr := &tar.Header{
			Name: entry.Name,
			Mode: mode,
			Size: int64(len(src)),
		}
		if err = tw.WriteHeader(hdr); err != nil {
			return err
		}
		if _, err = tw.Write(src); err != nil {
			return err
		}
	}
	if err = tw.Close(); err != nil {
		return err
	}
	if gw != nil {
		return gw.Close()
	}
	return nil
}
