package ast

// OutputPreferer is an optional capability interface implemented by AST operations
// that establish a natural output format (such as "table" or "mbox").
// Row-preserving operations (filters, sort, limit) intentionally do not implement
// it so upstream native preferences are inherited regardless of row count.
type OutputPreferer interface {
	PreferredOutputFormat() string
}

func (t *TableTransformer) PreferredOutputFormat() string {
	return "table"
}

func (g *GroupTransformer) PreferredOutputFormat() string {
	return "table"
}

func (o *CompoundStatement) PreferredOutputFormat() string {
	if o == nil {
		return ""
	}
	pref := ""
	for _, stmt := range o.Statements {
		if p := PreferredOutputFormat(stmt); p != "" {
			pref = p
		}
	}
	return pref
}

// PreferredOutputFormat returns the negotiated output format preference for op,
// or "" if op preserves whatever format was already active.
func PreferredOutputFormat(op Operation) string {
	if op == nil {
		return ""
	}
	if p, ok := op.(OutputPreferer); ok {
		return p.PreferredOutputFormat()
	}
	return ""
}
