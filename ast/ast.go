package ast

import (
	"fmt"
	"pimtrace"
	"pimtrace/dataformats/groupdata"
	"pimtrace/dataformats/tabledata"
	"pimtrace/funcs"
	"sort"
	"strings"
	"unicode"

	"github.com/arran4/go-evaluator"
	"github.com/arran4/lookup"
)

var (
	ErrUnknownFunction = fmt.Errorf("unknown function")
)

type Operation interface {
	Execute(d pimtrace.Data, ctx *evaluator.Context) (pimtrace.Data, error)
}

type CompoundStatement struct {
	Statements []Operation
}

func (o *CompoundStatement) Execute(d pimtrace.Data, ctx *evaluator.Context) (pimtrace.Data, error) {
	for _, op := range o.Statements {
		var err error
		d, err = op.Execute(d, ctx)
		if err != nil {
			return nil, err
		}
	}
	return d, nil
}

func (o *CompoundStatement) Simplify() Operation {
	if len(o.Statements) == 0 {
		return nil
	}
	if len(o.Statements) == 1 {
		return o.Statements[0]
	}
	var result []Operation
	for i, statement := range o.Statements {
		switch statement := statement.(type) {
		case *CompoundStatement:
			if result == nil {
				result = append([]Operation{}, o.Statements[:i]...)
			}
			result = append(result, statement.Statements...)
		default:
			if result == nil {
				continue
			}
			result = append(result, statement)
		}
	}
	if result != nil {
		o.Statements = result
	}
	return o
}

var _ Operation = (*CompoundStatement)(nil)

type ValueExpression interface {
	funcs.ValueExpression
	ColumnName() string
	evaluator.Term
}

type ConstantExpression string

func (ve ConstantExpression) ColumnName() string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return r
		}
		return '-'
	}, string(ve))
}

func (ve ConstantExpression) Execute(d pimtrace.Entry, ctx *evaluator.Context) (pimtrace.Value, error) {
	return pimtrace.SimpleStringValue(ve), nil
}

func (ve ConstantExpression) Evaluate(d interface{}, opts ...any) (interface{}, error) {
	return pimtrace.SimpleStringValue(ve), nil
}

type EntryExpression string

func (ve EntryExpression) ColumnName() string {
	ss := strings.SplitN(string(ve), ".", 2)
	s := ""
	if len(ss) > 1 {
		s = ss[1]
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return r
		}
		return '-'
	}, s)
}

func (ve EntryExpression) Execute(d pimtrace.Entry, ctx *evaluator.Context) (pimtrace.Value, error) {
	return d.Get(string(ve))
}

func (ve EntryExpression) Evaluate(d interface{}, opts ...any) (interface{}, error) {
	if w, ok := d.(evaluatorEntryWrapper); ok {
		d = w.Entry
	}
	eEntry, ok := d.(pimtrace.Entry)
	if !ok {
		return nil, fmt.Errorf("invalid entry type")
	}

	// Create adapter
	ep := NewEntryPathor(eEntry)

	// Use lookup to traverse
	// We need to pass the path string(ve) which might be "c.date"
	// lookup.Reflect(ep) returns a Reflector wrapping EntryPathor.
	// Reflector.Find(path) will call EntryPathor.Find(path) because we implemented Finder interface check in Reflector.

	res := lookup.Reflect(ep).Find(string(ve))
	return res.Raw(), nil
}

type OpFunc func(pimtrace.Value, pimtrace.Value) (bool, error)

func EqualOp(rhsv pimtrace.Value, lhsv pimtrace.Value) (bool, error) {
	return rhsv.String() == lhsv.String(), nil
}

var _ OpFunc = EqualOp

func ContainsOp(rhsv pimtrace.Value, lhsv pimtrace.Value) (bool, error) {
	return strings.Contains(rhsv.String(), lhsv.String()), nil
}

var _ OpFunc = ContainsOp

func IContainsOp(rhsv pimtrace.Value, lhsv pimtrace.Value) (bool, error) {
	return strings.Contains(strings.ToLower(rhsv.String()), strings.ToLower(lhsv.String())), nil
}

var _ OpFunc = IContainsOp

type Op struct {
	Op  string
	LHS ValueExpression
	RHS ValueExpression
}

func (e *Op) Evaluate(d interface{}, opts ...any) (bool, error) {
	if e.LHS == nil || e.RHS == nil {
		return false, fmt.Errorf("missing operands")
	}

	if w, ok := d.(evaluatorEntryWrapper); ok {
		d = w.Entry
	}
	eEntry, ok := d.(pimtrace.Entry)
	if !ok {
		return false, fmt.Errorf("invalid data type for Op evaluate")
	}

	expr := evaluator.ComparisonExpression{
		LHS:       evaluator.Self{},
		RHS:       evaluator.Self{},
		Operation: e.Op,
	}

	expr.LHS = e.LHS
	expr.RHS = e.RHS

	return expr.Evaluate(eEntry, opts...)
}

type FilterStatement struct {
	Expression *evaluator.Query
}

func (f FilterStatement) Execute(d pimtrace.Data, ctx *evaluator.Context) (pimtrace.Data, error) {
	return Filter(d, f.Expression, ctx)
}

var _ Operation = (*FilterStatement)(nil)

type FunctionExpression struct {
	Function string
	Args     []ValueExpression
	F        funcs.Function[ValueExpression]
}

func (fe *FunctionExpression) ColumnName() string {
	fe.LoadFunction()
	switch f := fe.F.(type) {
	case funcs.ColumnNamer[ValueExpression]:
		v := f.ColumnName(fe.Args)
		if len(v) > 0 {
			return v
		}
	}
	elems := []string{fe.Function}
	for _, arg := range fe.Args {
		elems = append(elems, arg.ColumnName())
	}
	return strings.Join(elems, "-")
}

func (fe *FunctionExpression) Execute(d pimtrace.Entry, ctx *evaluator.Context) (pimtrace.Value, error) {
	fe.LoadFunction()
	if fe.F == nil {
		return nil, fmt.Errorf("%w: %s", ErrUnknownFunction, fe.Function)
	}
	return fe.F.Run(d, fe.Args, ctx)
}

func (fe *FunctionExpression) LoadFunction() {
	if fe.F == nil {
		functions := funcs.Functions[ValueExpression]()
		if f, ok := functions[fe.Function]; ok {
			fe.F = f
		}
	}
}

func (fe *FunctionExpression) Evaluate(d interface{}, opts ...any) (interface{}, error) {
	if w, ok := d.(evaluatorEntryWrapper); ok {
		d = w.Entry
	}
	eEntry, ok := d.(pimtrace.Entry)
	if !ok {
		return nil, fmt.Errorf("invalid entry type")
	}
	// Extract context from opts if possible?
	// Evaluate signature takes opts.
	// FunctionExpression.Execute needs ctx.
	var ctx *evaluator.Context
	for _, opt := range opts {
		if c, ok := opt.(*evaluator.Context); ok {
			ctx = c
		}
	}
	return fe.Execute(eEntry, ctx)
}

var _ ValueExpression = (*FunctionExpression)(nil)

type EvaluatorFunctionExpression struct {
	Function string
	evaluator.FunctionExpression
}

func (fe *EvaluatorFunctionExpression) ColumnName() string {
	if fn, ok := funcs.Functions[ValueExpression]()[fe.Function]; ok {
		if cn, ok := fn.(funcs.ColumnNamer[ValueExpression]); ok {
			var veArgs []ValueExpression
			for _, arg := range fe.Args {
				if ve, ok := arg.(ValueExpression); ok {
					veArgs = append(veArgs, ve)
				}
			}
			if name := cn.ColumnName(veArgs); name != "" {
				return name
			}
		}
	}
	elems := []string{fe.Function}
	for _, arg := range fe.Args {
		if c, ok := arg.(ValueExpression); ok {
			elems = append(elems, c.ColumnName())
		}
	}
	return strings.Join(elems, "-")
}

func (fe *EvaluatorFunctionExpression) Execute(d pimtrace.Entry, ctx *evaluator.Context) (pimtrace.Value, error) {
	res, err := fe.Evaluate(d, ctx)
	if err != nil {
		return nil, err
	}
	if v, ok := res.(pimtrace.Value); ok {
		return v, nil
	}
	// Conversion logic if result is not pimtrace.Value
	return toPimtraceValue(res)
}

func toPimtraceValue(v interface{}) (pimtrace.Value, error) {
	if v == nil {
		return &pimtrace.SimpleNilValue{}, nil
	}
	switch val := v.(type) {
	case pimtrace.Value:
		return val, nil
	case int:
		return pimtrace.SimpleIntegerValue(val), nil
	case int64:
		return pimtrace.SimpleIntegerValue(int(val)), nil
	case float64:
		return pimtrace.SimpleFloatValue(val), nil
	case string:
		return pimtrace.SimpleStringValue(val), nil
	case []interface{}:
		var arr []pimtrace.Value
		for _, item := range val {
			pv, err := toPimtraceValue(item)
			if err != nil {
				return nil, err
			}
			arr = append(arr, pv)
		}
		return pimtrace.SimpleArrayValue(arr), nil
	}
	return nil, fmt.Errorf("cannot convert %T to pimtrace.Value", v)
}

// Evaluate is inherited from evaluator.FunctionExpression but we might need to wrap context?
// No, FunctionExpression.Evaluate does: arg.Evaluate(d).
// As long as arguments are ValueExpressions (which trigger Finder), it works.
// BUT arguments stored in evaluator.FunctionExpression are []Term.
// ValueExpression implements Term. So it works.

var _ ValueExpression = (*EvaluatorFunctionExpression)(nil)

type FunctionDef func(d pimtrace.Entry) (pimtrace.Value, error)

type ColumnExpression struct {
	Name      string
	Operation ValueExpression
}

const ColumnPolicyKey = "pimtrace.column_policy"

func collisionPolicyFromContext(ctx *evaluator.Context) pimtrace.CollisionPolicy {
	if ctx != nil && ctx.Variables != nil {
		if cp, ok := ctx.Variables[ColumnPolicyKey].(pimtrace.CollisionPolicy); ok && cp != "" {
			return cp
		}
	}
	return pimtrace.CollisionPolicyBestEffort
}

type TableTransformer struct {
	Columns []*ColumnExpression
}

func (t *TableTransformer) Execute(d pimtrace.Data, ctx *evaluator.Context) (pimtrace.Data, error) {
	colNames := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		colNames[i] = c.Name
	}
	policy := collisionPolicyFromContext(ctx)
	if policy == pimtrace.CollisionPolicyStrict {
		if _, err := pimtrace.ResolveColumnNames(colNames, policy); err != nil {
			return nil, fmt.Errorf("into table: %w", err)
		}
	}
	effectiveNames := colNames
	if policy == pimtrace.CollisionPolicyRename {
		var err error
		effectiveNames, err = pimtrace.ResolveColumnNames(colNames, policy)
		if err != nil {
			return nil, fmt.Errorf("into table: %w", err)
		}
	}
	storedPolicy := policy
	if storedPolicy == pimtrace.CollisionPolicyBestEffort {
		storedPolicy = ""
	}
	headers := pimtrace.BuildUniqueHeaderMap(effectiveNames)
	td := make([]*tabledata.Row, d.Len())
	for i := 0; i < d.Len(); i++ {
		r := make([]pimtrace.Value, len(t.Columns))
		e := d.Entry(i)
		for ci, c := range t.Columns {
			// Context is now passed to all ValueExpressions
			v, err := c.Operation.Execute(e, ctx)
			if err != nil {
				return nil, err
			}
			r[ci] = v
		}
		td[i] = &tabledata.Row{
			Headers:         headers,
			ColumnNames:     effectiveNames,
			CollisionPolicy: storedPolicy,
			Row:             r,
		}
	}
	return tabledata.Data(td), nil
}

var _ Operation = (*TableTransformer)(nil)

type SortDirection int

const (
	Ascending SortDirection = iota
	Descending
)

func (s SortDirection) String() string {
	if s == Descending {
		return "desc"
	}
	return "asc"
}

type SortKey struct {
	Expression ValueExpression
	Direction  SortDirection
}

type SortTransformer struct {
	Keys []SortKey
}

type SortPreparedRow struct {
	Entry         pimtrace.Entry
	OriginalIndex int
	Keys          []pimtrace.Value
}

type SortTransformerSorter struct {
	PreparedRows []SortPreparedRow
	Directions   []SortDirection
}

func (s *SortTransformerSorter) Len() int {
	return len(s.PreparedRows)
}

func (s *SortTransformerSorter) Less(i, j int) bool {
	for k := 0; k < len(s.PreparedRows[i].Keys); k++ {
		iv := s.PreparedRows[i].Keys[k]
		jv := s.PreparedRows[j].Keys[k]
		if iv.Equal(jv) {
			continue
		}
		if s.Directions[k] == Descending {
			return jv.Less(iv)
		}
		return iv.Less(jv)
	}
	return s.PreparedRows[i].OriginalIndex < s.PreparedRows[j].OriginalIndex
}

func (s *SortTransformerSorter) Swap(i, j int) {
	s.PreparedRows[i], s.PreparedRows[j] = s.PreparedRows[j], s.PreparedRows[i]
}

func (s *SortTransformer) Execute(d pimtrace.Data, ctx *evaluator.Context) (pimtrace.Data, error) {
	prepared := make([]SortPreparedRow, d.Len())
	for i := 0; i < d.Len(); i++ {
		entry := d.Entry(i)
		keys := make([]pimtrace.Value, len(s.Keys))
		for k, sk := range s.Keys {
			val, err := sk.Expression.Execute(entry, ctx)
			if err != nil {
				return nil, fmt.Errorf("error evaluating sort expression %s on row %d: %w", sk.Expression.ColumnName(), i, err)
			}
			if val == nil {
				val = &pimtrace.SimpleNilValue{}
			}
			keys[k] = val
		}
		prepared[i] = SortPreparedRow{
			Entry:         entry,
			OriginalIndex: i,
			Keys:          keys,
		}
	}

	dirs := make([]SortDirection, len(s.Keys))
	for i, sk := range s.Keys {
		dirs[i] = sk.Direction
	}

	sorter := &SortTransformerSorter{
		PreparedRows: prepared,
		Directions:   dirs,
	}
	sort.Sort(sorter)

	for i := 0; i < len(sorter.PreparedRows); i++ {
		d = d.SetEntry(i, sorter.PreparedRows[i].Entry)
	}
	return d, nil
}

var _ Operation = (*SortTransformer)(nil)

type LimitTransformer struct {
	Limit int
}

func (l *LimitTransformer) Execute(d pimtrace.Data, ctx *evaluator.Context) (pimtrace.Data, error) {
	if l.Limit < 0 {
		return nil, fmt.Errorf("limit cannot be negative")
	}
	if l.Limit < d.Len() {
		d = d.Truncate(l.Limit)
	}
	return d, nil
}

var _ Operation = (*LimitTransformer)(nil)

type GroupTransformer struct {
	Columns []*ColumnExpression
}

func (g *GroupTransformer) Execute(d pimtrace.Data, ctx *evaluator.Context) (pimtrace.Data, error) {
	colNames := make([]string, len(g.Columns))
	for i, c := range g.Columns {
		colNames[i] = c.Name
	}
	policy := collisionPolicyFromContext(ctx)
	if policy == pimtrace.CollisionPolicyStrict {
		if _, err := pimtrace.ResolveColumnNames(colNames, policy); err != nil {
			return nil, fmt.Errorf("into summary: %w", err)
		}
	}
	effectiveNames := colNames
	if policy == pimtrace.CollisionPolicyRename {
		var err error
		effectiveNames, err = pimtrace.ResolveColumnNames(colNames, policy)
		if err != nil {
			return nil, fmt.Errorf("into summary: %w", err)
		}
	}
	storedPolicy := policy
	if storedPolicy == pimtrace.CollisionPolicyBestEffort {
		storedPolicy = ""
	}
	headers := pimtrace.BuildUniqueHeaderMap(effectiveNames)
	td := make([]*groupdata.Row, 0)
	pos := map[string]int{}
	for i := 0; i < d.Len(); i++ {
		r := make([]pimtrace.Value, len(g.Columns))
		e := d.Entry(i)
		for ci, c := range g.Columns {
			v, err := c.Operation.Execute(e, ctx)
			if err != nil {
				return nil, err
			}
			r[ci] = v
		}
		key := pimtrace.SimpleArrayValue(r).String()
		if p, ok := pos[key]; ok {
			td[p].Contents = td[p].Contents.SetEntry(td[p].Contents.Len(), e)
		} else {
			pos[key] = len(td)
			self := d.NewSelf()
			self = self.SetEntry(self.Len(), e)
			td = append(td, &groupdata.Row{
				Headers:         headers,
				ColumnNames:     effectiveNames,
				CollisionPolicy: storedPolicy,
				Row:             pimtrace.SimpleArrayValue(r),
				Contents:        self,
			})
		}
	}
	return groupdata.Data(td), nil
}

var _ Operation = (*GroupTransformer)(nil)
