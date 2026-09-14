package typescript

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/reglyph/g8n/internal/generator/core"
	"github.com/reglyph/g8n/internal/parser"
	"github.com/reglyph/g8n/internal/parser/constraints"
	"github.com/reglyph/g8n/internal/printer"
	"github.com/reglyph/g8n/internal/spec"
)

func (g *tsGen) writeFieldLoad(p *printer.Printer, f *parser.Field) error {
	target := "e." + g.fieldName(f.Key)
	key := strconv.Quote(f.Key)

	hasDefault := f.HasDefault && !f.Sensitive

	p.Line("{")
	p.Indent()

	if f.Required {
		if !hasDefault {
			p.Linef("const v = m[%s];", key)
			p.Line("if (v === undefined || v === \"\") {")
			p.Indent()
			p.Linef("throw new Error('env: required variable %s is missing or empty');", key)
			p.Dedent()
			p.Line("}")

			if err := g.convertFromV(p, f, target, "v"); err != nil {
				return err
			}

			p.Dedent()
			p.Line("}")

			return nil
		}

		p.Linef("const v = m[%s];", key)
		p.Line("if (v === undefined || v === \"\") {")
		p.Indent()

		if err := g.writeDefaultValue(p, f, target); err != nil {
			return err
		}

		p.Dedent()
		p.Line("} else {")
		p.Indent()

		if err := g.convertFromV(p, f, target, "v"); err != nil {
			return err
		}

		p.Dedent()
		p.Line("}")

		p.Dedent()
		p.Line("}")

		return nil
	}

	p.Linef("const v = m[%s];", key)
	p.Line("if (v !== undefined && v !== \"\") {")
	p.Indent()

	if err := g.convertFromV(p, f, target, "v"); err != nil {
		return err
	}

	p.Dedent()

	if hasDefault {
		p.Line("} else {")
		p.Indent()

		if err := g.writeDefaultValue(p, f, target); err != nil {
			return err
		}

		p.Dedent()
	}

	p.Line("}")
	p.Dedent()
	p.Line("}")

	return nil
}

// convertFromV expands the value (mirroring goGen's expandStmt) and converts
// it into the target field.
func (g *tsGen) convertFromV(p *printer.Printer, f *parser.Field, target, src string) error {
	if core.Expandable(f) {
		p.Linef("const t = expandVars(%s, m);", src)
		src = "t"
	}

	return g.writeConversion(p, f, target, src)
}

func (g *tsGen) writeDefaultValue(p *printer.Printer, f *parser.Field, target string) error {
	lit, err := core.Literal(f, spec.LangTS)
	if err != nil {
		return err
	}

	if f.Kind.IsStringLike() {
		p.Linef("const t = %s;", core.ExpandExpr(f, lit))

		return g.writeConversion(p, f, target, "t")
	}

	p.Linef("%s = %s;", target, lit)

	return nil
}

func (g *tsGen) writeConversion(p *printer.Printer, f *parser.Field, target, src string) error {
	if err := g.writeValueCheck(p, f, src); err != nil {
		return err
	}

	g.writeConstraints(p, f, src)

	return g.writeAssignment(p, f, target, src)
}

func (g *tsGen) writeValueCheck(p *printer.Printer, f *parser.Field, src string) error {
	switch f.Kind {
	case spec.KindURL:
		p.Linef("if (!isValidUrl(%s)) {", src)
		p.Indent()
		g.writeURLError(p, f, src)
		p.Dedent()
		p.Line("}")

	case spec.KindEmail:
		p.Linef("const at = %s.indexOf(\"@\");", src)
		p.Linef("const dot = %s.lastIndexOf(\".\");", src)
		p.Line("if (at <= 0 || dot <= at + 1) {")
		p.Indent()
		g.writeEmailError(p, f, src)
		p.Dedent()
		p.Line("}")

	case spec.KindEnum:
		p.Linef("if (!(%s as readonly string[]).includes(%s)) {", g.enumValuesName(f), src)
		p.Indent()
		g.writeEnumError(p, f, src)
		p.Dedent()
		p.Line("}")

	case spec.KindString, spec.KindInt, spec.KindInt64, spec.KindBool, spec.KindFloat64, spec.KindPort:
		// nothing to validate

	default:
		return fmt.Errorf("unknown kind %s for variable %s", f.Kind, f.Key)
	}

	return nil
}

func (g *tsGen) writeAssignment(p *printer.Printer, f *parser.Field, target, src string) error {
	switch f.Kind {
	case spec.KindInt:
		g.writeIntegerAssign(p, f, target, src, "an integer")

	case spec.KindInt64:
		g.writeIntegerAssign(p, f, target, src, "an int64")

	case spec.KindPort:
		p.Linef("const n = parseIntStrict(%s);", src)
		p.Line("if (n === null) {")
		p.Indent()
		g.writeConvError(p, f, "an integer", src)
		p.Dedent()
		p.Line("}")
		p.Linef("if (n < %d || n > %d) {", spec.PortMin, spec.PortMax)
		p.Indent()
		g.writePortError(p, f)
		p.Dedent()
		p.Line("}")
		p.Linef("%s = n;", target)

	case spec.KindBool:
		p.Linef("const b = parseBoolStrict(%s);", src)
		p.Line("if (b === null) {")
		p.Indent()
		g.writeConvError(p, f, "a boolean", src)
		p.Dedent()
		p.Line("}")
		p.Linef("%s = b;", target)

	case spec.KindFloat64:
		p.Linef("if (!floatValueRx.test(%s)) {", src)
		p.Indent()
		g.writeThrow(p, f, "value \"${"+src+"}\" is not a float64", "value is not a float64")
		p.Dedent()
		p.Line("}")
		p.Linef("const f = Number(%s);", src)
		p.Line("if (!Number.isFinite(f)) {")
		p.Indent()
		g.writeThrow(p, f, "value \"${"+src+"}\" is out of range for float64", "value is out of range for float64")
		p.Dedent()
		p.Line("}")
		p.Linef("%s = f;", target)

	case spec.KindString, spec.KindURL, spec.KindEmail:
		p.Linef("%s = %s;", target, src)

	case spec.KindEnum:
		p.Linef("%s = %s as %s;", target, src, g.enumTypeName(f))

	default:
		return fmt.Errorf("unknown kind %s for variable %s", f.Kind, f.Key)
	}

	return nil
}

func (g *tsGen) writeConstraints(p *printer.Printer, f *parser.Field, src string) {
	cs := parser.BuildConstraints(f)
	if len(cs) == 0 {
		return
	}

	for _, c := range cs {
		c.Emit(p, f, src, g.regexVar(f), spec.LangTS)
	}
}

// writeIntegerAssign parses an integer and then rejects values a double would round.
func (g *tsGen) writeIntegerAssign(p *printer.Printer, f *parser.Field, target, src, what string) {
	p.Linef("const n = parseIntStrict(%s);", src)
	p.Line("if (n === null) {")
	p.Indent()
	g.writeConvError(p, f, what, src)
	p.Dedent()
	p.Line("}")
	p.Line("if (!Number.isSafeInteger(n)) {")
	p.Indent()
	g.writePrecisionError(p, f, src)
	p.Dedent()
	p.Line("}")
	p.Linef("%s = n;", target)
}

// writeThrow emits a load error, keeping the value itself out of the message for sensitive fields.
func (g *tsGen) writeThrow(p *printer.Printer, f *parser.Field, msg, sensitiveMsg string) {
	if f.Sensitive {
		p.Line("throw new Error('env: " + f.Key + ": " + sensitiveMsg + "');")
		return
	}

	p.Line("throw new Error(`env: " + f.Key + ": " + msg + "`);")
}

func (g *tsGen) writeConvError(p *printer.Printer, f *parser.Field, what, src string) {
	g.writeThrow(p, f, "value \"${"+src+"}\" is not "+what, "value is not "+what)
}

// writePrecisionError rejects values a double cannot hold exactly, which would
// otherwise be silently rounded.
func (g *tsGen) writePrecisionError(p *printer.Printer, f *parser.Field, src string) {
	g.writeThrow(p, f,
		"value \"${"+src+"}\" is out of the range a JavaScript number represents exactly",
		"value is out of the range a JavaScript number represents exactly")
}

func (g *tsGen) writePortError(p *printer.Printer, f *parser.Field) {
	g.writeThrow(p, f,
		fmt.Sprintf("port ${n} is out of range %d..%d", spec.PortMin, spec.PortMax),
		fmt.Sprintf("port is out of range %d..%d", spec.PortMin, spec.PortMax))
}

func (g *tsGen) writeURLError(p *printer.Printer, f *parser.Field, src string) {
	g.writeThrow(p, f, "value \"${"+src+"}\" is not a valid URL", "value is not a valid URL")
}

func (g *tsGen) writeEmailError(p *printer.Printer, f *parser.Field, src string) {
	g.writeThrow(p, f, "value \"${"+src+"}\" is not a valid email", "value is not a valid email")
}

func (g *tsGen) writeEnumError(p *printer.Printer, f *parser.Field, src string) {
	quoted := make([]string, len(f.Enum))

	for i, v := range f.Enum {
		quoted[i] = constraints.JSEscape(v)
	}

	allowed := "[" + strings.Join(quoted, ", ") + "]"

	g.writeThrow(p, f,
		"value \"${"+src+"}\" is not in the allowed list "+allowed,
		"value is not in the allowed list "+allowed)
}
