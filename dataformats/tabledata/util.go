package tabledata

import (
	"encoding/csv"
	"fmt"
	"io"
	"pimtrace"
)

func RowsToData(r ...[]*Row) (result []Data) {
	result = make([]Data, len(r))
	for i, e := range r {
		result[i] = e
	}
	return
}

func ReadCSV(r io.Reader, fType string, fName string, ops ...any) ([]*Row, error) {
	policy := pimtrace.CollisionPolicyBestEffort
	for _, op := range ops {
		if cp, ok := op.(pimtrace.CollisionPolicy); ok && cp != "" {
			policy = cp
		}
	}

	storedPolicy := policy
	if storedPolicy == pimtrace.CollisionPolicyBestEffort {
		storedPolicy = ""
	}
	var colNames []string
	var header map[string]int
	var result []*Row
	cr := csv.NewReader(r)
	for l := 0; ; l++ {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("csv read: %w", err)
		}
		if rec == nil {
			break
		}
		if l == 0 {
			colNames = append([]string(nil), rec...)
			if policy == pimtrace.CollisionPolicyStrict {
				if _, err := pimtrace.ResolveColumnNames(colNames, pimtrace.CollisionPolicyStrict); err != nil {
					return nil, fmt.Errorf("csv header %s: %w", fName, err)
				}
			}
			header = pimtrace.BuildUniqueHeaderMap(colNames)
			continue
		}
		rv := make([]pimtrace.Value, len(rec))
		for i, e := range rec {
			rv[i] = pimtrace.SimpleStringValue(e)
		}
		result = append(result, &Row{
			Headers:         header,
			ColumnNames:     colNames,
			CollisionPolicy: storedPolicy,
			Row:             rv,
		})
	}
	return result, nil
}
