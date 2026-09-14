package generator_test

import (
	"bufio"
	"os"
	"strings"
	"testing"

	"github.com/reglyph/g8n/internal/generator/golang"
	"github.com/reglyph/g8n/internal/generator/typescript"
	"github.com/reglyph/g8n/internal/parser"
)

const semanticsSchema = `# @package=env
# @type=float64
FLOAT=

# @type=int64
INT64=

# @type=int
INT=

# @type=bool
BOOL=

# @type=port
PORT=

# @type=url
URL=

# @type=email
EMAIL=
`

// semanticsCase is one line of testdata/semantics.txt.
type semanticsCase struct {
	kind  string
	value string
	want  string
}

// TestRuntimeSemantics feeds an edge-value corpus through both generated loaders
// and requires the same verdict from each, so the two languages cannot drift.
func TestRuntimeSemantics(t *testing.T) {
	s, err := parser.ParseString("semantics.env.schema", semanticsSchema)
	if err != nil {
		t.Fatal(err)
	}

	goSrc, err := golang.Generate(s)
	if err != nil {
		t.Fatal(err)
	}

	tsSrc, err := typescript.Generate(s)
	if err != nil {
		t.Fatal(err)
	}

	cases := readSemanticsCorpus(t)

	envs := make([]map[string]string, len(cases))
	for i, c := range cases {
		envs[i] = map[string]string{c.kind: c.value}
	}

	// Go is asserted first, in its own subtest: a missing tsc skips the rest of
	// the test, and a skip must not hide a Go failure.
	goOut := loadGoBatch(t, goSrc, envs)

	t.Run("go", func(t *testing.T) {
		for i, c := range cases {
			if status, body := splitOutcome(goOut[i]); status != goStatus(c.want) {
				t.Errorf("set %s=%q: got %s %q, want %s", c.kind, c.value, status, body, c.want)
			}
		}
	})

	tsOut := loadTSBatch(t, tsSrc, envs)

	t.Run("ts", func(t *testing.T) {
		for i, c := range cases {
			if status, body := splitOutcome(tsOut[i]); status != tsStatus(c.want) {
				t.Errorf("set %s=%q: got %s %q, want %s", c.kind, c.value, status, body, c.want)
			}
		}

		for i, c := range cases {
			statusGo, bodyGo := splitOutcome(goOut[i])
			statusTS, bodyTS := splitOutcome(tsOut[i])

			if statusGo != "ok" || statusTS != "ok" {
				continue
			}

			goValues, tsValues := canonicalValues(t, bodyGo, bodyTS)

			if goValues != tsValues {
				t.Errorf("set %s=%q: loaded values differ:\n go %s\n ts %s", c.kind, c.value, goValues, tsValues)
			}
		}
	})
}

// TestInt64BeyondSafeIntegerIsRejected pins the one intentional asymmetry in the
// runtime semantics. Go holds the full int64 range, while TypeScript refuses a
// value a double cannot represent exactly rather than silently loading a
// different number.
func TestInt64BeyondSafeIntegerIsRejected(t *testing.T) {
	s, err := parser.ParseString("big.env.schema", "# @package=env\n# @type=int64\nBIG=\n")
	if err != nil {
		t.Fatal(err)
	}

	goSrc, err := golang.Generate(s)
	if err != nil {
		t.Fatal(err)
	}

	tsSrc, err := typescript.Generate(s)
	if err != nil {
		t.Fatal(err)
	}

	envs := []map[string]string{{"BIG": "9223372036854775807"}}

	status, body := splitOutcome(loadGoBatch(t, goSrc, envs)[0])
	if status != "ok" || !strings.Contains(body, "9223372036854775807") {
		t.Errorf("go: %s %q, want the exact int64 value", status, body)
	}

	status, body = splitOutcome(loadTSBatch(t, tsSrc, envs)[0])
	if status != "err" || !strings.Contains(body, "represents exactly") {
		t.Errorf("ts: %s %q, want a precision error", status, body)
	}
}

// goStatus is the outcome the Go loader must produce for a corpus class.
func goStatus(class string) string {
	if class == "err" {
		return "err"
	}

	return "ok"
}

// tsStatus is the outcome the TypeScript loader must produce for a corpus class.
func tsStatus(class string) string {
	if class == "ok" {
		return "ok"
	}

	return "err"
}

func readSemanticsCorpus(t *testing.T) []semanticsCase {
	t.Helper()

	data, err := os.ReadFile("testdata/semantics.txt")
	if err != nil {
		t.Fatal(err)
	}

	var out []semanticsCase

	sc := bufio.NewScanner(strings.NewReader(string(data)))

	for sc.Scan() {
		line := sc.Text()

		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.Split(line, "\t")
		if len(parts) != 3 {
			t.Fatalf("malformed corpus line %q", line)
		}

		out = append(out, semanticsCase{kind: parts[0], value: parts[1], want: parts[2]})
	}

	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}

	if len(out) == 0 {
		t.Fatal("semantics corpus is empty")
	}

	return out
}
