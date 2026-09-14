package typescript

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reglyph/g8n/internal/generator/core"
	"github.com/reglyph/g8n/internal/generator/fixtures"
	"github.com/reglyph/g8n/internal/parser"
	"github.com/reglyph/g8n/internal/spec"
)

var update = flag.Bool("update", false, "rewrite golden files")

func TestTSZeroLiteral(t *testing.T) {
	cases := []struct {
		kind spec.Kind
		want string
	}{
		{spec.KindString, `""`},
		{spec.KindURL, `""`},
		{spec.KindEmail, `""`},
		{spec.KindEnum, `""`},
		{spec.KindInt, "0"},
		{spec.KindPort, "0"},
		{spec.KindInt64, "0"},
		{spec.KindBool, "false"},
		{spec.KindFloat64, "0"},
	}

	for _, c := range cases {
		f := &parser.Field{Key: "K", Kind: c.kind}

		if got, _ := core.Literal(f, spec.LangTS); got != c.want {
			t.Errorf("zero literal for %v = %q, want %q", c.kind, got, c.want)
		}
	}
}

func TestTSLiteral(t *testing.T) {
	field := func(kind spec.Kind, def string) *parser.Field {
		return &parser.Field{Key: "K", Kind: kind, Default: def, HasDefault: def != ""}
	}

	cases := []struct {
		name string
		f    *parser.Field
		want string
		err  bool
	}{
		{"string", field(spec.KindString, "hello"), `"hello"`, false},
		{"url", field(spec.KindURL, "http://reglyph.dev"), `"http://reglyph.dev"`, false},
		{"email", field(spec.KindEmail, "a@b.co"), `"a@b.co"`, false},
		{"enum", field(spec.KindEnum, "dev"), `"dev"`, false},
		{"int canonical", field(spec.KindInt, "08"), "8", false},
		{"int bad", field(spec.KindInt, "abc"), "", true},
		{"int64", field(spec.KindInt64, "67"), "67", false},
		{"int64 bad", field(spec.KindInt64, "x"), "", true},
		{"float", field(spec.KindFloat64, "0.5"), "0.5", false},
		{"float bad", field(spec.KindFloat64, "x"), "", true},
		{"bool canonical", field(spec.KindBool, "TRUE"), "true", false},
		{"bool bad", field(spec.KindBool, "maybe"), "", true},
		{"unknown kind", field(spec.Kind(99), "x"), "", true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := core.Literal(c.f, spec.LangTS)

			if c.err && err == nil {
				t.Fatalf("expected error, got %q", got)
			}

			if !c.err && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got != c.want {
				t.Errorf("literal = %q, want %q", got, c.want)
			}
		})
	}
}

func TestTSFieldName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"DB_HOST", "dbHost"},
		{"ENV", "envValue"},
	}

	for _, c := range cases {
		g := &tsGen{}

		if got := g.fieldName(c.in); got != c.want {
			t.Errorf("fieldName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTSEnumNames(t *testing.T) {
	g := &tsGen{}

	f := &parser.Field{Key: "APP_ENV"}
	if got := g.enumValuesName(f); got != "appEnvValues" {
		t.Errorf("enumValuesName = %q, want appEnvValues", got)
	}

	if got := g.enumTypeName(f); got != "AppEnv" {
		t.Errorf("enumTypeName = %q, want AppEnv", got)
	}
}

func TestTSCheckFieldNames(t *testing.T) {
	fieldName := (&tsGen{}).fieldName

	if err := core.CheckFieldNames(&parser.Schema{Fields: []*parser.Field{
		{Key: "A", Line: 1},
		{Key: "B", Line: 2},
	}}, fieldName); err != nil {
		t.Fatalf("no collision expected, got %v", err)
	}

	err := core.CheckFieldNames(&parser.Schema{Fields: []*parser.Field{
		{Key: "DB_HOST", Line: 1},
		{Key: "db_host", Line: 2},
	}}, fieldName)
	if err == nil || !strings.Contains(err.Error(), "collides") {
		t.Fatalf("want collision error, got %v", err)
	}

	err = core.CheckFieldNames(&parser.Schema{Fields: []*parser.Field{
		{Key: "_", Line: 1},
	}}, fieldName)
	if err == nil || !strings.Contains(err.Error(), "not a valid identifier") {
		t.Fatalf("want invalid identifier error, got %v", err)
	}
}

func TestTSComputeUses(t *testing.T) {
	g := &tsGen{schema: &parser.Schema{Fields: []*parser.Field{
		{Key: "A", Kind: spec.KindString},
		{Key: "B", Kind: spec.KindEnum, Enum: []string{"x"}},
		{Key: "C", Kind: spec.KindInt},
		{Key: "D", Kind: spec.KindURL},
		{Key: "E", Kind: spec.KindString, Sensitive: true},
		{Key: "F", Kind: spec.KindString, Required: true, HasDefault: true},
	}}}

	if err := g.computeUses(); err != nil {
		t.Fatal(err)
	}

	for _, k := range []string{"int", "url"} {
		if !g.uses[k] {
			t.Errorf("uses[%q] = false, want true", k)
		}
	}

	if !g.hasEnum {
		t.Error("hasEnum = false, want true")
	}

	if !g.hasExpand {
		t.Error("hasExpand = false, want true")
	}
}

func TestGenerateTSRejectsInvalidKey(t *testing.T) {
	s, err := parser.ParseString("t.env.schema", "# @package=env\n_=x\n")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := Generate(s); err == nil || !strings.Contains(err.Error(), "not a valid identifier") {
		t.Fatalf("want invalid identifier error, got %v", err)
	}
}

func TestGenerateTSRejectsJSIncompatibleRegex(t *testing.T) {
	for _, pattern := range []string{`(?P<n>x)`, `\A^x`, `x\z`, `[[:alpha:]]`} {
		t.Run(pattern, func(t *testing.T) {
			s, err := parser.ParseString("t.env.schema", "# @package=env\n# @regex="+pattern+"\nK=\n")
			if err != nil {
				t.Fatal(err)
			}

			if _, err := Generate(s); err == nil || !strings.Contains(err.Error(), "does not support") {
				t.Fatalf("want JavaScript incompatibility error, got %v", err)
			}
		})
	}
}

func TestGenerateTSAcceptsJSCompatibleRegex(t *testing.T) {
	s, err := parser.ParseString("t.env.schema", "# @package=env\n# @regex=(?<n>x)\nK=\n")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := Generate(s); err != nil {
		t.Fatalf("JS-compatible named group rejected: %v", err)
	}
}

func TestJSDocEscape(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"plain", "plain"},
		{"*/", `*\/`},
		{"a*/b", `a*\/b`},
		{`*\*/`, `*\*\/`},
		{`*/*/`, `*\/*\/`},
	} {
		got := jsDocEscape(c.in)

		if got != c.want {
			t.Errorf("jsDocEscape(%q) = %q, want %q", c.in, got, c.want)
		}

		if strings.Contains(got, "*/") {
			t.Errorf("jsDocEscape(%q) = %q still terminates the comment", c.in, got)
		}
	}
}

func TestGenerateTSEscapesDocComment(t *testing.T) {
	s, err := parser.ParseString("t.env.schema", "# @package=env\n# */ } export const INJECTED = \"pwned\"; interface Z { /*\nK=x\n")
	if err != nil {
		t.Fatal(err)
	}

	out, err := Generate(s)
	if err != nil {
		t.Fatal(err)
	}

	want := `/** *\/ } export const INJECTED = "pwned"; interface Z { /* */`

	if !strings.Contains(string(out), want) {
		t.Fatalf("doc terminator must be neutralized, got:\n%s", out)
	}

	tsCheck(t, out)
}

func TestGenerateTSGolden(t *testing.T) {
	for _, c := range []struct {
		name, schema, golden string
	}{
		{"basic", fixtures.BasicSchema, "testdata/basic.golden"},
		{"constraints", fixtures.ConstraintsSchema, "testdata/constraints.golden"},
		{"minimal", fixtures.MinimalSchema, "testdata/minimal.golden"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, err := parser.ParseString(c.name+".env.schema", c.schema)
			if err != nil {
				t.Fatal(err)
			}

			out, err := Generate(s)
			if err != nil {
				t.Fatal(err)
			}

			if *update {
				// #nosec G306 -- generated source must stay readable by all users of the repo
				if err := os.WriteFile(c.golden, out, 0o644); err != nil {
					t.Fatal(err)
				}

				return
			}

			want, err := os.ReadFile(c.golden)
			if err != nil {
				t.Fatalf("missing golden file %s (run with -update): %v", c.golden, err)
			}

			if string(out) != string(want) {
				t.Errorf("generated output mismatch\n--- got ---\n%s\n--- want ---\n%s", out, want)
			}
		})
	}
}

func TestGenerateTSOutputTypeChecks(t *testing.T) {
	for _, c := range []struct{ name, schema string }{
		{"basic", fixtures.BasicSchema},
		{"constraints", fixtures.ConstraintsSchema},
		{"minimal", fixtures.MinimalSchema},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, err := parser.ParseString(c.name+".env.schema", c.schema)
			if err != nil {
				t.Fatal(err)
			}

			out, err := Generate(s)
			if err != nil {
				t.Fatal(err)
			}

			tsCheck(t, out)
		})
	}
}

func tsCheck(t *testing.T, src []byte) {
	t.Helper()

	dir := t.TempDir()
	file := filepath.Join(dir, "env.ts")

	if err := os.WriteFile(file, src, 0o600); err != nil {
		t.Fatal(err)
	}

	// The target is pinned: without it tsc defaults to ES5 and rejects Set,
	// Number.parseInt and Array.prototype.includes.
	TSCompile(t, "--strict", "--noEmit", "--target", "es2020", file)
}
