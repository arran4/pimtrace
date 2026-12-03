package shared

import (
	"fmt"
	"strings"
)

// ExtensionRule maps a conservative filename suffix (case-insensitive) to an input type.
type ExtensionRule struct {
	Suffix    string
	InputType string
}

// InferInputTypeByExtension resolves an input type from a filename using longest
// case-insensitive suffix matching. Ambiguous or unknown extensions return an
// actionable error listing the valid explicit -input-type options.
func InferInputTypeByExtension(filename string, rules []ExtensionRule, validTypes []string) (string, error) {
	lower := strings.ToLower(strings.TrimSpace(filename))
	bestLen := 0
	bestType := ""
	for _, rule := range rules {
		suf := strings.ToLower(rule.Suffix)
		if suf == "" {
			continue
		}
		if strings.HasSuffix(lower, suf) && len(suf) > bestLen {
			bestLen = len(suf)
			bestType = rule.InputType
		}
	}
	if bestType != "" {
		return bestType, nil
	}
	if len(validTypes) > 0 {
		return "", fmt.Errorf("cannot infer -input-type from filename %q; specify -input-type explicitly (supported: %s)", filename, strings.Join(validTypes, ", "))
	}
	return "", fmt.Errorf("cannot infer -input-type from filename %q; please specify -input-type explicitly", filename)
}
