package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os/exec"
	"pimtrace"
	"pimtrace/cmd/shared"
	"pimtrace/dataformats"
	"strings"
	"testing"

	"github.com/arran4/go-evaluator/parser/simple"
)

func TestCLI_JSONAndJSONLOutputs(t *testing.T) {
	csvInput := "Category,Amount\nFood,100\nTravel,45\nFood,50\n"

	run := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := shared.Run(&shared.Config{
			Stdout:       &stdout,
			Stderr:       &stderr,
			Stdin:        strings.NewReader(csvInput),
			Args:         args,
			Name:         "csvtrace",
			InputHandler: InputHandler,
			OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, out io.Writer) error {
				return dataformats.OutputHandler(data, outputType, outputFile, customOutputs, out)
			},
		})
		return code, stdout.String(), stderr.String()
	}

	t.Run("summary jsonl and ndjson alias work with go-evaluator", func(t *testing.T) {
		for _, fmtName := range []string{"jsonl", "ndjson"} {
			code, stdout, stderr := run(
				"-parser", "basic", "-input", "-", "-input-type", "csv", "-output-type", fmtName,
				"into", "summary", "c.Category", "calculate", "f.sum[c.Amount]", "sort", "c.Category", "asc",
			)
			if code != 0 {
				t.Fatalf("%s exit = %d, stderr = %s", fmtName, code, stderr)
			}
			lines := strings.Split(strings.TrimSpace(stdout), "\n")
			if len(lines) != 2 {
				t.Fatalf("%s expected 2 lines, got %d: %q", fmtName, len(lines), stdout)
			}

			// Interoperate with go-evaluator (same map[string]interface{} pipeline as jsonlfilter)
			q, err := simple.Parse(`Category is "Food"`)
			if err != nil {
				t.Fatalf("go-evaluator parse: %v", err)
			}
			var matched []string
			for _, line := range lines {
				var obj map[string]interface{}
				if err := json.Unmarshal([]byte(line), &obj); err != nil {
					t.Fatalf("unmarshal jsonl %q: %v", line, err)
				}
				ok, err := q.Evaluate(obj)
				if err != nil {
					t.Fatalf("go-evaluator evaluate(%s): %v", line, err)
				}
				if ok {
					matched = append(matched, line)
				}
			}
			if len(matched) != 1 || !strings.Contains(matched[0], `"sum-Amount":150`) {
				t.Errorf("%s go-evaluator match = %v", fmtName, matched)
			}
		}
	})

	t.Run("json array pipes cleanly into jq", func(t *testing.T) {
		jqPath, err := exec.LookPath("jq")
		if err != nil {
			t.Skip("jq not installed")
		}
		code, stdout, stderr := run(
			"-parser", "basic", "-input", "-", "-input-type", "csv", "-output-type", "json",
			"into", "summary", "c.Category", "calculate", "f.sum[c.Amount]", "sort", "c.Category", "asc",
		)
		if code != 0 {
			t.Fatalf("exit = %d, stderr = %s", code, stderr)
		}
		cmd := exec.Command(jqPath, "-r", `.[] | "\(.Category)=\(."sum-Amount")"`)
		cmd.Stdin = strings.NewReader(stdout)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("jq failed: %v\n%s", err, out)
		}
		if strings.TrimSpace(string(out)) != "Food=150\nTravel=45" {
			t.Errorf("jq output = %q", string(out))
		}
	})
}
