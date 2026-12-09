package expr

import (
	"strings"

	"github.com/viant/sqlparser/node"
)

// Binary represents binary expr
type Binary struct {
	X, Y node.Node
	Op   string
}

func (b *Binary) Normalize() *Binary {
	if b == nil {
		return nil
	}
	normalized := *b
	if left, ok := normalized.X.(*Binary); ok {
		normalized.X = left.Normalize()
	}
	right, ok := normalized.Y.(*Binary)
	if !ok {
		return &normalized
	}
	normalized.Y = right.Normalize()
	right = normalized.Y.(*Binary)
	leftPrecedence, rightPrecedence := binaryPrecedence(normalized.Op), binaryPrecedence(right.Op)
	if rightPrecedence != 0 && (leftPrecedence > rightPrecedence || leftAssociativeValueOperator(normalized.Op, right.Op)) {
		xBin := (&Binary{X: normalized.X, Y: right.X, Op: normalized.Op}).Normalize()
		return (&Binary{X: xBin, Y: right.Y, Op: right.Op}).Normalize()
	}
	return &normalized
}

func binaryPrecedence(op string) int {
	switch strings.ToUpper(strings.TrimSpace(op)) {
	case ":=":
		return -1 // MySQL assignment binds below OR and associates right to left.
	case "OR":
		return 1
	case "AND":
		return 2
	case "GLOB", "NOT GLOB":
		return 3
	case "=", "!=", "<>", ">=", "<=", ">", "<", "IN", "NOT IN", "IS NOT", "IS", "LIKE", "NOT LIKE", "REGEXP", "NOT REGEXP", "RLIKE", "NOT RLIKE", "BETWEEN":
		return 4
	case "ESCAPE":
		return 5
	case "|":
		return 6
	case "^":
		return 7
	case "&":
		return 8
	case "<<", ">>":
		return 9
	case "+", "-":
		return 10
	case "*", "/", "%":
		return 11
	case "||":
		return 12
	case "AGAINST":
		return 13
	default:
		return 0
	}
}

func leftAssociativeValueOperator(left, right string) bool {
	leftPrecedence, rightPrecedence := binaryPrecedence(left), binaryPrecedence(right)
	if leftPrecedence == 0 || leftPrecedence != rightPrecedence {
		return false
	}
	switch leftPrecedence {
	case 3, 6, 7, 8, 9, 10, 11, 12:
		return true
	default:
		return false
	}
}

func (b *Binary) Walk(fn func(ident node.Node, values *Values, operator, parentOperator string) error) error {
	b = b.Normalize()
	switch b.Op[0] {
	case 'A', 'O', 'a', 'o':
		if x, ok := b.X.(*Binary); ok {
			if err := x.walk(fn, b.Op); err != nil {
				return err
			}
		}
		if y, ok := b.Y.(*Binary); ok {
			if err := y.walk(fn, b.Op); err != nil {
				return err
			}
		}
		if y, ok := b.Y.(*Parenthesis); ok {
			if nested, ok := y.X.(*Binary); ok {
				if err := nested.walk(fn, b.Op); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return b.walk(fn, "")

}

func (b *Binary) walk(fn func(ident node.Node, values *Values, operator, parentOperator string) error, operator string) error {
	switch b.Op[0] {
	case 'A', 'O', 'a', 'o':
		if x, ok := b.X.(*Binary); ok {
			if err := x.walk(fn, b.Op); err != nil {
				return err
			}
		}
		if y, ok := b.Y.(*Binary); ok {
			if err := y.walk(fn, b.Op); err != nil {
				return err
			}
		}
		return nil
	}

	sel, values, err := b.Predicate()
	if err != nil {
		return err
	}
	err = fn(sel, values, b.Op, operator)
	if err != nil {
		return err
	}

	if binY, ok := b.Y.(*Binary); ok {
		if nested, ok := binY.Y.(*Binary); ok {
			if err = nested.walk(fn, binY.Op); err != nil {
				return err
			}
		}
	}
	if nested, ok := b.Y.(*Parenthesis); ok {
		if nestedBin, ok := nested.X.(*Binary); ok {
			if err = nestedBin.walk(fn, b.Op); err != nil {
				return err
			}
		}
	}
	return nil
}

// Predicate binary predicate or nil
func (b *Binary) Predicate() (node.Node, *Values, error) {
	switch b.Op[0] {
	case 'A', 'O':
		return nil, nil, nil
	}
	identifier := b.Identifier()
	if identifier == nil {
		return nil, nil, nil
	}
	values, err := b.Values()
	if err != nil {
		return nil, nil, err
	}
	return identifier, values, nil
}

// Placeholder returns  placeholder
func (b *Binary) Placeholder() *Placeholder {
	r, ok := b.X.(*Placeholder)
	if ok {
		return r
	}
	r, ok = b.Y.(*Placeholder)
	return r
}

// HasPlaceholder returns true if x or y operand is placeholder
func (b *Binary) HasPlaceholder() bool {
	if _, ok := b.X.(*Placeholder); ok {
		return ok
	}
	_, ok := b.Y.(*Placeholder)
	return ok
}

// Parenthesis returns parenthesis
func (b *Binary) Parenthesis() *Parenthesis {
	if p, ok := b.X.(*Parenthesis); ok {
		return p
	}
	p, _ := b.Y.(*Parenthesis)
	return p
}

// HasIdentifier returns true if x or y opperand is identity
func (b *Binary) HasIdentifier() bool {
	return b.Identifier() != nil
}

// Identifier returns an identifier node or nil
func (b *Binary) Identifier() node.Node {
	if x := Identity(b.X); x != nil {
		return x
	}
	return Identity(b.Y)
}

func (b *Binary) Ident() *Ident {
	if x, ok := b.X.(*Ident); ok {
		return x
	}
	if y, ok := b.Y.(*Ident); ok {
		return y
	}
	return nil
}

func (b *Binary) SelectorIdent(root string) *Ident {
	if x, ok := b.X.(*Selector); ok {
		if x.Name == root {
			return x.X.(*Ident)
		}
		return nil
	}
	if y, ok := b.Y.(*Selector); ok {
		if y.Name == root {
			return y.X.(*Ident)
		}
	}
	return nil
}

// Values returns expression values
func (b *Binary) Values() (*Values, error) {
	if x := Identity(b.X); x == nil {
		return NewValues(b.X)
	}
	return NewValues(b.Y)
}

// NewBinary returns a binary expr
func NewBinary(x node.Node) *Binary {
	return &Binary{X: x}
}
