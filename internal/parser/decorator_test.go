package parser

import (
	"strings"
	"testing"

	"github.com/reglyph/g8n/internal/spec"
)

func TestIsDecoratorEmptyLine(t *testing.T) {
	if isDecorator("") || isDecorator("   ") {
		t.Error("isDecorator must return false for lines without tokens")
	}
}

func TestSplitParamsParenAware(t *testing.T) {
	if got := splitParams("a,(b,c),d"); len(got) != 3 || got[0] != "a" || got[1] != "(b,c)" || got[2] != "d" {
		t.Errorf("splitParams(a,(b,c),d) = %#v", got)
	}

	if got := splitParams(""); got != nil {
		t.Errorf("splitParams() = %#v, want nil", got)
	}
}

func TestRegexWithCommaInGroup(t *testing.T) {
	s, err := ParseString("", "# @type=string(regex=^(a,b)+$)\nK=\n")
	if err != nil {
		t.Fatal(err)
	}

	f := s.FieldByKey("K")
	if f == nil || f.Regex != "^(a,b)+$" {
		t.Fatalf("regex = %q, want ^(a,b)+$", f.Regex)
	}

	if len(s.Warnings) != 0 {
		t.Errorf("warnings = %v, want none", s.Warnings)
	}
}

func TestEnumValueWithCommaInParens(t *testing.T) {
	s, err := ParseString("", "# @type=enum(one,(two,three))\nK=\n")
	if err != nil {
		t.Fatal(err)
	}

	f := s.FieldByKey("K")
	if f == nil {
		t.Fatal("field K missing")
	}

	if len(f.Enum) != 2 || f.Enum[0] != "one" || f.Enum[1] != "(two,three)" {
		t.Errorf("enum = %#v, want [one (two,three)]", f.Enum)
	}
}

func TestDecoratorNameParenWithoutEquals(t *testing.T) {
	if got := decoratorName("@out(path=x)"); got != "@out" {
		t.Errorf("decoratorName(@out(path=x)) = %q, want @out", got)
	}
}

func TestApplyCommentBlockRootDecorator(t *testing.T) {
	s := &Schema{}
	f := &Field{Key: "K"}

	if err := applyCommentBlock(s, []string{"@package=pkg"}, f, func(string, ...any) {}); err != nil {
		t.Fatalf("applyCommentBlock: %v", err)
	}

	if s.Package != "pkg" {
		t.Errorf("Package = %q, want pkg", s.Package)
	}

	if len(f.Docs) != 0 {
		t.Errorf("root decorator must not become docs, got %v", f.Docs)
	}

	if f.HasDecorators {
		t.Error("HasDecorators must be false for root decorators only")
	}
}

func TestParseBarePackageWarning(t *testing.T) {
	s, err := ParseString("", "# @package\nK=\n")
	if err != nil {
		t.Fatal(err)
	}

	if len(s.Warnings) == 0 || !strings.Contains(s.Warnings[0], "@package required a value") {
		t.Errorf("want @package warning, got %v", s.Warnings)
	}
}

func TestParseBareOutWarning(t *testing.T) {
	s, err := ParseString("", "# @out\nK=\n")
	if err != nil {
		t.Fatal(err)
	}

	if len(s.Warnings) == 0 || !strings.Contains(s.Warnings[0], "requires a path parameter") {
		t.Errorf("want @out warning, got %v", s.Warnings)
	}
}

func TestParseOutParamWithoutEquals(t *testing.T) {
	s, err := ParseString("", "# @out(path)\nK=\n")
	if err != nil {
		t.Fatal(err)
	}

	if s.OutPath != "" {
		t.Errorf("OutPath = %q, want empty", s.OutPath)
	}

	if len(s.Warnings) == 0 || !strings.Contains(s.Warnings[0], "requires a path parameter") {
		t.Errorf("want @out warning, got %v", s.Warnings)
	}
}

func TestParseOutPackageParam(t *testing.T) {
	s, err := ParseString("", "# @out(package=foo)\nK=\n")
	if err != nil {
		t.Fatal(err)
	}

	if s.Package != "foo" {
		t.Errorf("Package = %q, want foo", s.Package)
	}

	if len(s.Warnings) == 0 || !strings.Contains(s.Warnings[0], "requires a path parameter") {
		t.Errorf("want @out path warning, got %v", s.Warnings)
	}
}

func TestParseNonDecoratorTokenInLine(t *testing.T) {
	s, err := ParseString("", "# @required foo\nK=\n")
	if err != nil {
		t.Fatal(err)
	}

	if !s.FieldByKey("K").Required {
		t.Error("@required lost in multi-token line")
	}

	if len(s.Warnings) != 0 {
		t.Errorf("want no warnings, got %v", s.Warnings)
	}
}

func TestParseDefaultInMultiTokenLine(t *testing.T) {
	s, err := ParseString("", "# @required @default=1\nK=\n")
	if err != nil {
		t.Fatal(err)
	}

	f := s.FieldByKey("K")
	if !f.Required || !f.HasDefault || f.Default != "1" {
		t.Errorf("required/default lost: %+v", f)
	}
}

func TestParseUnknownDecoratorInLoop(t *testing.T) {
	s, err := ParseString("", "# @unknown\nK=\n")
	if err != nil {
		t.Fatal(err)
	}

	if len(s.Warnings) == 0 || !strings.Contains(s.Warnings[0], "unknown decorator @unknown") {
		t.Errorf("want unknown decorator warning, got %v", s.Warnings)
	}
}

func TestParseStandaloneDefault(t *testing.T) {
	s, err := ParseString("", "# @default=5\nK=\n")
	if err != nil {
		t.Fatal(err)
	}

	f := s.FieldByKey("K")
	if !f.HasDefault || f.Default != "5" {
		t.Errorf("default lost: %+v", f)
	}
}

func TestParseTypeUnclosedParen(t *testing.T) {
	_, err := ParseString("", "# @type=url(abc\nK=http://x.dev\n")
	if err == nil || !strings.Contains(err.Error(), "missing the closing ')'") {
		t.Fatalf("want closing paren error, got %v", err)
	}
}

func TestParseUnknownTypeRejected(t *testing.T) {
	s, err := ParseString("", "# @type=bigint\nK=\n")
	if err == nil || !strings.Contains(err.Error(), `unknown @type="bigint"`) {
		t.Fatalf("want unknown @type error, got %v", err)
	}

	if s != nil {
		t.Error("schema must be nil on a parse error")
	}
}

func TestParseEnumNoValues(t *testing.T) {
	s, err := ParseString("", "# @type=enum()\nK=\n")
	if err != nil {
		t.Fatal(err)
	}

	if len(s.Warnings) == 0 || !strings.Contains(s.Warnings[0], "comma-separated") {
		t.Errorf("want enum warning, got %v", s.Warnings)
	}
}

func TestParseTypeOptionWithoutEquals(t *testing.T) {
	_, err := ParseString("", "# @type=string(foo)\nK=\n")
	if err == nil || !strings.Contains(err.Error(), `unsupported @type option "foo"`) {
		t.Fatalf("want unsupported option error, got %v", err)
	}
}

func TestParseStartsWithEmptyValue(t *testing.T) {
	s, err := ParseString("", "# @type=string(startsWith=)\nK=\n")
	if err != nil {
		t.Fatal(err)
	}

	if len(s.Warnings) == 0 || !strings.Contains(s.Warnings[0], "startsWith requires a non-empty value") {
		t.Errorf("want startsWith warning, got %v", s.Warnings)
	}
}

func TestParseRegexEmptyValue(t *testing.T) {
	s, err := ParseString("", "# @type=string(regex=)\nK=\n")
	if err != nil {
		t.Fatal(err)
	}

	if len(s.Warnings) == 0 || !strings.Contains(s.Warnings[0], "regex requires a non-empty value") {
		t.Errorf("want regex warning, got %v", s.Warnings)
	}
}

func TestParseRegexOnNonStringKind(t *testing.T) {
	_, err := ParseString("", "# @type=port(regex=^1)\nP=\n")
	if err == nil || !strings.Contains(err.Error(), "only supported for string-like types") {
		t.Fatalf("want string-like error, got %v", err)
	}
}

func TestParseUnknownTypeOption(t *testing.T) {
	_, err := ParseString("", "# @type=string(foo=bar)\nK=\n")
	if err == nil || !strings.Contains(err.Error(), `unknown @type option "foo"`) {
		t.Fatalf("want unknown option error, got %v", err)
	}
}

func TestParseStartsWithOnNonStringKindStandalone(t *testing.T) {
	_, err := ParseString("", "# @type=int\n# @startsWith=sk-\nK=\n")
	if err == nil || !strings.Contains(err.Error(), "only supported for string-like types") {
		t.Fatalf("want string-like error, got %v", err)
	}
}

func TestParseConstraintBeforeTypeRejected(t *testing.T) {
	_, err := ParseString("", "# @startsWith=5\n# @type=int\nK=512\n")
	if err == nil || !strings.Contains(err.Error(), "only supported for string-like types") {
		t.Fatalf("decorator order must not decide whether the combination is legal, got %v", err)
	}
}

func TestParseGreedyDecoratorSwallowingRejected(t *testing.T) {
	_, err := ParseString("", "# @regex=^[a-z]+ @sensitive\nK=\n")
	if err == nil || !strings.Contains(err.Error(), "put each decorator on its own line") {
		t.Fatalf("want ambiguous decorator error, got %v", err)
	}
}

func TestParseStandaloneStartsWithEmpty(t *testing.T) {
	s, err := ParseString("", "# @startsWith=\nK=\n")
	if err != nil {
		t.Fatal(err)
	}

	if len(s.Warnings) == 0 || !strings.Contains(s.Warnings[0], "startsWith requires a non-empty value") {
		t.Errorf("want startsWith warning, got %v", s.Warnings)
	}
}

func TestParseDuplicateTypeWarns(t *testing.T) {
	s, err := ParseString("", "# @type=port\n# @type=int\nK=\n")
	if err != nil {
		t.Fatal(err)
	}

	f := s.FieldByKey("K")
	if f == nil {
		t.Fatal("field K missing")
	}

	if f.Kind != spec.KindInt {
		t.Errorf("kind = %v, want last @type to win (int)", f.Kind)
	}

	if len(s.Warnings) == 0 || !strings.Contains(s.Warnings[0], "@type already declared") {
		t.Errorf("want duplicate @type warning, got %v", s.Warnings)
	}
}
