// Package golang generates Go source from an environment schema.
package golang

import (
	"fmt"

	"go/format"

	"github.com/reglyph/g8n/internal/generator/core"
	"github.com/reglyph/g8n/internal/naming"
	"github.com/reglyph/g8n/internal/parser"
	"github.com/reglyph/g8n/internal/printer"
	"github.com/reglyph/g8n/internal/spec"
)

var reservedFieldNames = map[string]string{
	"Env":           "EnvValue",
	"SensitiveKeys": "SensitiveKeysValue",
	"Load":          "LoadValue",
	"LoadFrom":      "LoadFromValue",
	"ExpandVars":    "ExpandVarsValue",
}

type goGen struct {
	schema    *parser.Schema
	uses      map[string]bool
	hasEnum   bool
	hasExpand bool
	hasFloat  bool
	hasURL    bool
}

func (g *goGen) fieldName(key string) string {
	n := naming.GoFieldName(key)

	if repl, ok := reservedFieldNames[n]; ok {
		return repl
	}

	return n
}

// Generate renders the schema as a Go source file.
func Generate(s *parser.Schema) ([]byte, error) {
	return (&goGen{schema: s}).build()
}

func (g *goGen) build() ([]byte, error) {
	if err := core.CheckFieldNames(g.schema, g.fieldName); err != nil {
		return nil, err
	}

	if err := g.computeUses(); err != nil {
		return nil, err
	}

	var p printer.Printer
	if err := g.writeHeader(&p); err != nil {
		return nil, err
	}

	g.writeImports(&p)
	g.writeStruct(&p)
	g.writeSensitiveKeys(&p)

	if err := g.writeLoaders(&p); err != nil {
		return nil, err
	}

	g.writeEnumHelper(&p)
	g.writeExpandHelper(&p)
	g.writeFloatRx(&p)
	g.writeURLHelper(&p)
	g.writeRegexVars(&p)

	formatted, err := format.Source(p.Bytes())
	if err != nil {
		return nil, fmt.Errorf("generated source for schema %q is not valid Go: %w", g.schema.SourcePath, err)
	}

	return formatted, nil
}

// kindImports lists the imports each kind's load path needs; the map is also the
// set of kinds a Go loader can render.
var kindImports = map[spec.Kind][]string{
	spec.KindString:  {},
	spec.KindEmail:   {},
	spec.KindEnum:    {},
	spec.KindInt:     {"strconv"},
	spec.KindInt64:   {"strconv"},
	spec.KindBool:    {"strconv"},
	spec.KindPort:    {"strconv"},
	spec.KindFloat64: {"strconv", "regexp"},
	spec.KindURL:     {"net/url", "strconv"},
}

func (g *goGen) computeUses() error {
	g.uses = map[string]bool{"os": true, "strings": true}

	for _, f := range g.schema.Fields {
		imports, ok := kindImports[f.Kind]
		if !ok {
			return fmt.Errorf("unknown kind %s for variable %s", f.Kind, f.Key)
		}

		for _, imp := range imports {
			g.uses[imp] = true
		}

		g.hasFloat = g.hasFloat || f.Kind == spec.KindFloat64
		g.hasURL = g.hasURL || f.Kind == spec.KindURL
		g.hasEnum = g.hasEnum || f.Kind == spec.KindEnum

		if f.Required && (!f.HasDefault || f.Sensitive) {
			g.uses["fmt"] = true
		}

		if f.Kind != spec.KindString {
			g.uses["fmt"] = true
		}

		if f.StartsWith != "" || f.HasRegex() {
			g.uses["fmt"] = true

			if f.HasRegex() {
				g.uses["regexp"] = true
			}
		}

		if core.Expandable(f) {
			g.hasExpand = true
			g.uses["regexp"] = true
		}
	}

	return nil
}
