package main

import (
	"io"
	"path/filepath"
	"pimtrace/cmd/shared"
	"pimtrace/internal/scenariotest"
	"testing"
)

func TestScenarios(t *testing.T) {
	bin := scenariotest.BuildBinary(t, ".", "csvtrace")
	scenariotest.RunDir(t, scenariotest.Options{
		Dir: filepath.Join("..", "..", "testdata", "scenarios", "csvtrace"),
		InProc: func(stdin io.Reader, stdout, stderr io.Writer, args []string) int {
			return shared.Run(newConfig(stdin, stdout, stderr, args, "csvtrace"))
		},
		Binary: bin,
	})
}
