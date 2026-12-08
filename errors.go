package pimtrace

import (
	"fmt"
	"strings"
)

// SkippedRecord captures source/member/record context and the underlying cause
// for a single record skipped during best-effort input parsing.
type SkippedRecord struct {
	Source  string
	Member  string
	Ordinal int
	Err     error
}

func (r SkippedRecord) String() string {
	var loc []string
	if r.Source != "" {
		loc = append(loc, r.Source)
	}
	if r.Member != "" {
		loc = append(loc, "member "+r.Member)
	}
	if r.Ordinal > 0 {
		loc = append(loc, fmt.Sprintf("record %d", r.Ordinal))
	}
	prefix := strings.Join(loc, " ")
	if prefix == "" {
		prefix = "record"
	}
	if r.Err != nil {
		return fmt.Sprintf("%s: %v", prefix, r.Err)
	}
	return prefix
}

// PartialResultError indicates that a stream or archive was partially parsed,
// and some unreadable or invalid records were intentionally skipped in best-effort mode.
// Callers can inspect Skipped, Records, and unwrap underlying causes via errors.Is/errors.As.
type PartialResultError struct {
	Skipped int
	Message string
	Records []SkippedRecord
}

func (e *PartialResultError) Error() string {
	count := e.Skipped
	if count == 0 && len(e.Records) > 0 {
		count = len(e.Records)
	}
	var details []string
	for _, r := range e.Records {
		details = append(details, r.String())
	}
	base := e.Message
	if len(details) > 0 {
		detailStr := strings.Join(details, "; ")
		if base != "" {
			return fmt.Sprintf("partial result: %s (skipped %d records: %s)", base, count, detailStr)
		}
		return fmt.Sprintf("partial result: skipped %d records: %s", count, detailStr)
	}
	if count == 0 {
		return base
	}
	return fmt.Sprintf("partial result: %s (skipped %d records)", base, count)
}

// Unwrap returns all underlying skipped-record errors for errors.Is / errors.As.
func (e *PartialResultError) Unwrap() []error {
	if len(e.Records) == 0 {
		return nil
	}
	errs := make([]error, 0, len(e.Records))
	for _, r := range e.Records {
		if r.Err != nil {
			errs = append(errs, r.Err)
		}
	}
	return errs
}
