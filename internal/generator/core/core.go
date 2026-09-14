// Package core holds the checks shared by all language generators.
package core

import (
	"fmt"
	"regexp"

	"github.com/reglyph/g8n/internal/parser"
)

var identifierRx = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// CheckFieldNames rejects keys whose generated field name is not an identifier,
// and reports two variables whose generated names collide under the naming scheme.
func CheckFieldNames(s *parser.Schema, fieldName func(string) string) error {
	seen := make(map[string]*parser.Field, len(s.Fields))

	for _, f := range s.Fields {
		name := fieldName(f.Key)

		if !identifierRx.MatchString(name) {
			return fmt.Errorf("variable %s: derived field name %q is not a valid identifier", f.Key, name)
		}

		if first, ok := seen[name]; ok {
			return fmt.Errorf("line %d: variable %q: field name %q collides with variable %q declared on line %d",
				f.Line, f.Key, name, first.Key, first.Line)
		}

		seen[name] = f
	}

	return nil
}
