package pimtrace

import (
	"errors"
	"fmt"
)

var (
	// ErrDuplicateColumn indicates duplicate column names were rejected under strict collision policy.
	ErrDuplicateColumn = errors.New("duplicate column")
	// ErrAmbiguousColumn indicates a name lookup matched multiple columns.
	ErrAmbiguousColumn = errors.New("ambiguous column")
)

// CollisionPolicy controls how duplicate column names are handled.
type CollisionPolicy string

const (
	CollisionPolicyBestEffort CollisionPolicy = "best-effort"
	CollisionPolicyStrict     CollisionPolicy = "strict"
	CollisionPolicyRename     CollisionPolicy = "rename"
)

// ParseCollisionPolicy parses a user-supplied collision policy flag value.
func ParseCollisionPolicy(s string) (CollisionPolicy, error) {
	switch CollisionPolicy(s) {
	case "", CollisionPolicyBestEffort:
		return CollisionPolicyBestEffort, nil
	case CollisionPolicyStrict:
		return CollisionPolicyStrict, nil
	case CollisionPolicyRename:
		return CollisionPolicyRename, nil
	default:
		return "", fmt.Errorf("invalid column-policy %q (expected best-effort, strict, or rename)", s)
	}
}

// ResolveColumnNames returns deterministic unique column names for raw ordered headers
// according to policy.
//
// Under best-effort and rename policies, the first occurrence of each name keeps its
// raw spelling when possible, and subsequent duplicates receive a deterministic "_N"
// suffix starting at 2 while skipping any name already present in raw or already assigned.
// Under strict policy, any duplicate returns ErrDuplicateColumn.
func ResolveColumnNames(raw []string, policy CollisionPolicy) ([]string, error) {
	if policy == "" {
		policy = CollisionPolicyBestEffort
	}
	if len(raw) == 0 {
		return nil, nil
	}

	firstPos := make(map[string]int, len(raw))
	for i, name := range raw {
		if prev, exists := firstPos[name]; exists {
			if policy == CollisionPolicyStrict {
				return nil, fmt.Errorf("%w: %q appears at 1-based positions %d and %d", ErrDuplicateColumn, name, prev+1, i+1)
			}
		} else {
			firstPos[name] = i
		}
	}

	// Reserve all distinct raw names first so suffixing never collides with a
	// pre-existing column such as "Amount_2".
	used := make(map[string]struct{}, len(raw))
	for _, name := range raw {
		used[name] = struct{}{}
	}

	resolved := make([]string, len(raw))
	seen := make(map[string]bool, len(raw))
	for i, name := range raw {
		if !seen[name] {
			seen[name] = true
			resolved[i] = name
			continue
		}
		suffix := i + 1
		if suffix < 2 {
			suffix = 2
		}
		candidate := fmt.Sprintf("%s_%d", name, suffix)
		for {
			if _, taken := used[candidate]; !taken {
				break
			}
			suffix++
			candidate = fmt.Sprintf("%s_%d", name, suffix)
		}
		used[candidate] = struct{}{}
		resolved[i] = candidate
	}
	return resolved, nil
}

// BuildUniqueHeaderMap builds a map containing only unambiguous column names -> 0-based index.
// Ambiguous names are omitted so map lookups never silently pick one duplicate over another.
func BuildUniqueHeaderMap(names []string) map[string]int {
	counts := make(map[string]int, len(names))
	for _, n := range names {
		counts[n]++
	}
	m := make(map[string]int, len(names))
	for i, n := range names {
		if counts[n] == 1 {
			m[n] = i
		}
	}
	return m
}
