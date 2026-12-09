package sqlparser

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/viant/sqlparser/expr"
	"github.com/viant/sqlparser/node"
)

func TestLikeEscape(t *testing.T) {
	const query = "SELECT id FROM agencies WHERE account_id = ? AND (UPPER(name) LIKE ? ESCAPE '!' OR contact NOT LIKE $pattern ESCAPE $escape)"
	parsed, err := ParseQuery(query, WithStructuralValidation())
	require.NoError(t, err)
	got := Stringify(parsed)
	require.Contains(t, got, "UPPER(name) LIKE ? ESCAPE '!' OR contact NOT LIKE $pattern ESCAPE $escape")
	_, err = ParseQuery(got, WithStructuralValidation())
	require.NoError(t, err)
	var args []string
	Traverse(parsed, func(n node.Node) bool {
		if value, ok := n.(*expr.Placeholder); ok {
			args = append(args, value.Name)
		}
		return true
	})
	require.Equal(t, []string{"?", "?", "$pattern", "$escape"}, args)
	_, err = ParseQuery("SELECT id FROM agencies WHERE name LIKE ? ESCAPE", WithStructuralValidation())
	require.Error(t, err)
}
