package generator_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reglyph/g8n/internal/generator/fixtures"
	"github.com/reglyph/g8n/internal/generator/golang"
	"github.com/reglyph/g8n/internal/generator/typescript"
	"github.com/reglyph/g8n/internal/parser"
)

// jsonNull fills the fields an optional TS property leaves unset.
var jsonNull = json.RawMessage("null")

// enumQuotesErr pins the allowed-list rendering of awkward enum values.
const enumQuotesErr = `env: APP_ENV: value "invalid" is not in the allowed list [it's, a` + "`" + `b, a${x}b, 50% off]`

// scene loads env through both generated loaders and checks they agree.
type scene struct {
	name string
	env  map[string]string

	// Errors carry the language's own wording, so they are asserted per language.
	// An empty errGo marks a scene that must load successfully.
	errGo string
	errTS string

	// values, when set, is the canonical JSON object both loaders must produce.
	values string
}

// TestParityGoTS runs the same scenarios through the generated Go and TypeScript.
func TestParityGoTS(t *testing.T) {
	cases := []struct {
		name   string
		schema string
		scenes []scene
	}{
		{"basic", fixtures.BasicSchema, []scene{
			{name: "missing required", env: map[string]string{},
				errGo: `env: required variable "API_KEY" is missing or empty`,
				errTS: `env: required variable "API_KEY" is missing or empty`},
			{name: "all defaults", env: map[string]string{"API_KEY": "x"},
				values: `{"adminemail":null,"apikey":"x","apiurl":"http://localhost","appenv":"dev",` +
					`"appurl":"${DB_HOST}-primary","dbhost":"db","dbport":5432,"debug":false,` +
					`"greeting":"hello","jitter":0.5,"maxuploadbytes":1048576,"optionalnodefault":null}`},
			{name: "bad int", env: map[string]string{"API_KEY": "x", "DB_PORT": "abc"},
				errGo: `env: DB_PORT: value "abc" is not an integer: strconv.Atoi: parsing "abc": invalid syntax`,
				errTS: `env: DB_PORT: value "abc" is not an integer`},
			{name: "port zero", env: map[string]string{"API_KEY": "x", "DB_PORT": "0"},
				errGo: "env: DB_PORT: port 0 is out of range 1..65535",
				errTS: "env: DB_PORT: port 0 is out of range 1..65535"},
			{name: "port too big", env: map[string]string{"API_KEY": "x", "DB_PORT": "70000"},
				errGo: "env: DB_PORT: port 70000 is out of range 1..65535",
				errTS: "env: DB_PORT: port 70000 is out of range 1..65535"},
			{name: "bad enum", env: map[string]string{"API_KEY": "x", "APP_ENV": "invalid"},
				errGo: `env: APP_ENV: value "invalid" is not in the allowed list [dev, staging, prod]`,
				errTS: `env: APP_ENV: value "invalid" is not in the allowed list [dev, staging, prod]`},
			{name: "bad url", env: map[string]string{"API_KEY": "x", "API_URL": "not-a-url"},
				errGo: `env: API_URL: value "not-a-url" is not a valid URL`,
				errTS: `env: API_URL: value "not-a-url" is not a valid URL`},
			{name: "relative url", env: map[string]string{"API_KEY": "x", "API_URL": "/x"},
				errGo: `env: API_URL: value "/x" is not a valid URL`,
				errTS: `env: API_URL: value "/x" is not a valid URL`},
			{name: "hostless url", env: map[string]string{"API_KEY": "x", "API_URL": "http://"},
				errGo: `env: API_URL: value "http://" is not a valid URL`,
				errTS: `env: API_URL: value "http://" is not a valid URL`},
			{name: "url port overflow", env: map[string]string{"API_KEY": "x", "API_URL": "http://h:99999"},
				errGo: `env: API_URL: value "http://h:99999" is not a valid URL`,
				errTS: `env: API_URL: value "http://h:99999" is not a valid URL`},
			{name: "url stray escape", env: map[string]string{"API_KEY": "x", "API_URL": "http://h/%"},
				errGo: `env: API_URL: value "http://h/%" is not a valid URL`,
				errTS: `env: API_URL: value "http://h/%" is not a valid URL`},
			{name: "url with percent escape", env: map[string]string{"API_KEY": "x", "API_URL": "http://h/a%20b"}},
			{name: "opaque url", env: map[string]string{"API_KEY": "x", "API_URL": "mailto:a@b"}},
			{name: "bad int64", env: map[string]string{"API_KEY": "x", "MAX_UPLOAD_BYTES": "abc"},
				errGo: `env: MAX_UPLOAD_BYTES: value "abc" is not an int64: strconv.ParseInt: parsing "abc": invalid syntax`,
				errTS: `env: MAX_UPLOAD_BYTES: value "abc" is not an int64`},
			{name: "bad float", env: map[string]string{"API_KEY": "x", "JITTER": "abc"},
				errGo: `env: JITTER: value "abc" is not a float64`,
				errTS: `env: JITTER: value "abc" is not a float64`},
			{name: "go literal float", env: map[string]string{"API_KEY": "x", "JITTER": "0x1p2"},
				errGo: `env: JITTER: value "0x1p2" is not a float64`,
				errTS: `env: JITTER: value "0x1p2" is not a float64`},
			{name: "underscored float", env: map[string]string{"API_KEY": "x", "JITTER": "1_000.5"},
				errGo: `env: JITTER: value "1_000.5" is not a float64`,
				errTS: `env: JITTER: value "1_000.5" is not a float64`},
			{name: "float overflow", env: map[string]string{"API_KEY": "x", "JITTER": "1e400"},
				errGo: `env: JITTER: value "1e400" is out of range for float64`,
				errTS: `env: JITTER: value "1e400" is out of range for float64`},
			{name: "infinite float", env: map[string]string{"API_KEY": "x", "JITTER": "Inf"},
				errGo: `env: JITTER: value "Inf" is not a float64`,
				errTS: `env: JITTER: value "Inf" is not a float64`},
			{name: "nan float", env: map[string]string{"API_KEY": "x", "JITTER": "NaN"},
				errGo: `env: JITTER: value "NaN" is not a float64`,
				errTS: `env: JITTER: value "NaN" is not a float64`},
			{name: "negative zero", env: map[string]string{"API_KEY": "x", "JITTER": "-0"},
				values: `{"adminemail":null,"apikey":"x","apiurl":"http://localhost","appenv":"dev",` +
					`"appurl":"${DB_HOST}-primary","dbhost":"db","dbport":5432,"debug":false,` +
					`"greeting":"hello","jitter":0,"maxuploadbytes":1048576,"optionalnodefault":null}`},
			{name: "bad bool", env: map[string]string{"API_KEY": "x", "DEBUG": "maybe"},
				errGo: `env: DEBUG: value "maybe" is not a boolean: strconv.ParseBool: parsing "maybe": invalid syntax`,
				errTS: `env: DEBUG: value "maybe" is not a boolean`},
			{name: "one bool", env: map[string]string{"API_KEY": "x", "DEBUG": "1"}},
			{name: "bad email", env: map[string]string{"API_KEY": "x", "ADMIN_EMAIL": "no-at"},
				errGo: `env: ADMIN_EMAIL: value "no-at" is not a valid email`,
				errTS: `env: ADMIN_EMAIL: value "no-at" is not a valid email`},
			{name: "email without dot", env: map[string]string{"API_KEY": "x", "ADMIN_EMAIL": "a@b"},
				errGo: `env: ADMIN_EMAIL: value "a@b" is not a valid email`,
				errTS: `env: ADMIN_EMAIL: value "a@b" is not a valid email`},
			{name: "enum and port ok", env: map[string]string{"API_KEY": "x", "APP_ENV": "prod", "DB_PORT": "5432"}},
			{name: "first field error wins", env: map[string]string{"API_KEY": "x", "DB_PORT": "abc", "ADMIN_EMAIL": "bad"},
				errGo: `env: DB_PORT: value "abc" is not an integer: strconv.Atoi: parsing "abc": invalid syntax`,
				errTS: `env: DB_PORT: value "abc" is not an integer`},
		}},
		{"enum quotes", "# @package=env\n# @type=enum(it's,a`b,a${x}b,50% off)\nAPP_ENV=\n", []scene{
			{name: "bad enum", env: map[string]string{"APP_ENV": "invalid"},
				errGo: enumQuotesErr,
				errTS: enumQuotesErr},
			{name: "good enum", env: map[string]string{"APP_ENV": "a`b"}},
		}},
		{"constraints", fixtures.ConstraintsSchema, []scene{
			{name: "all defaults", env: map[string]string{}},
			{name: "bad startsWith", env: map[string]string{"SERVICE": "bad"},
				errGo: `env: SERVICE: value "bad" does not start with "sk_"`,
				errTS: `env: SERVICE: value "bad" does not start with "sk_"`},
			{name: "good startsWith", env: map[string]string{"SERVICE": "sk_good"}},
			{name: "bad regex", env: map[string]string{"TOKEN": "zz"},
				errGo: `env: TOKEN: value "zz" does not match the required pattern`,
				errTS: `env: TOKEN: value "zz" does not match the required pattern`},
			{name: "good regex", env: map[string]string{"TOKEN": "0123456789abcdef0123456789abcdef"}},
			{name: "port zero", env: map[string]string{"WEB_PORT": "0"},
				errGo: "env: WEB_PORT: port 0 is out of range 1..65535",
				errTS: "env: WEB_PORT: port 0 is out of range 1..65535"},
			{name: "port too big", env: map[string]string{"WEB_PORT": "99999"},
				errGo: "env: WEB_PORT: port 99999 is out of range 1..65535",
				errTS: "env: WEB_PORT: port 99999 is out of range 1..65535"},
			{name: "bad float", env: map[string]string{"RATIO": "x"},
				errGo: `env: RATIO: value "x" is not a float64`,
				errTS: `env: RATIO: value "x" is not a float64`},
		}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, err := parser.ParseString(c.name+".env.schema", c.schema)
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

			for _, sc := range c.scenes {
				t.Run(sc.name, func(t *testing.T) {
					// The Go half is asserted before the TypeScript half runs: a missing
					// tsc skips the subtest, and a skip must not hide a Go failure.
					statusGo, bodyGo := splitOutcome(loadGo(t, goSrc, sc.env))
					checkOutcome(t, "go", sc.errGo, statusGo, bodyGo)

					statusTS, bodyTS := splitOutcome(loadTS(t, tsSrc, sc.env))
					checkOutcome(t, "ts", sc.errTS, statusTS, bodyTS)

					if statusGo != statusTS {
						t.Fatalf("outcome differs: go %s %q, ts %s %q", statusGo, bodyGo, statusTS, bodyTS)
					}

					if sc.errGo != "" {
						return
					}

					goValues, tsValues := canonicalValues(t, bodyGo, bodyTS)

					if goValues != tsValues {
						t.Errorf("loaded values differ:\n go %s\n ts %s", goValues, tsValues)
					}

					if sc.values != "" && goValues != sc.values {
						t.Errorf("loaded values = %s, want %s", goValues, sc.values)
					}
				})
			}
		})
	}
}

// goHarness reads one JSON env object per stdin line and dumps each loaded Env
// as a JSON object keyed by the env tag.
const goHarness = `package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
)

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for sc.Scan() {
		if len(sc.Bytes()) == 0 {
			continue
		}

		var m map[string]string
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			fmt.Println("err harness: " + err.Error())
			continue
		}

		environ := make([]string, 0, len(m))
		for k, v := range m {
			environ = append(environ, k+"="+v)
		}

		e, err := LoadFrom(environ)
		if err != nil {
			fmt.Println("err " + err.Error())
			continue
		}

		fmt.Println("ok " + dump(e))
	}
}

func dump(env any) string {
	rv := reflect.ValueOf(env)
	out := make(map[string]any, rv.NumField())

	for i := 0; i < rv.NumField(); i++ {
		tag := rv.Type().Field(i).Tag.Get("env")
		fv := rv.Field(i)

		if fv.Kind() == reflect.Ptr {
			if fv.IsNil() {
				out[tag] = nil
				continue
			}

			fv = fv.Elem()
		}

		if fv.Kind() == reflect.Float64 {
			out[tag] = finiteFloat(fv.Float())
			continue
		}

		out[tag] = fv.Interface()
	}

	b, err := json.Marshal(out)
	if err != nil {
		return "marshal: " + err.Error()
	}

	return string(b)
}

// finiteFloat spells out the values encoding/json refuses to encode, and folds
// the negative zero onto zero, which the two languages merely print differently.
func finiteFloat(f float64) any {
	switch {
	case math.IsInf(f, 1):
		return "Inf"
	case math.IsInf(f, -1):
		return "-Inf"
	case math.IsNaN(f):
		return "NaN"
	case f == 0:
		return float64(0)
	default:
		return f
	}
}
`

// tsHarness mirrors goHarness so both payloads are directly comparable.
const tsHarness = `const fs = require("node:fs");
// argv[1] is this harness; the compiled module arrives as argv[2].
const m = require(process.argv[2]);

const dump = (e) => {
  const out = {};

  for (const [k, v] of Object.entries(e)) {
    if (typeof v === "number" && !Number.isFinite(v)) {
      out[k] = Number.isNaN(v) ? "NaN" : v > 0 ? "Inf" : "-Inf";
    } else {
      out[k] = v;
    }
  }

  return JSON.stringify(out);
};

for (const line of fs.readFileSync(0, "utf8").split("\n")) {
  if (!line.trim()) {
    continue;
  }

  try {
    console.log("ok " + dump(m.LoadFrom(JSON.parse(line))));
  } catch (err) {
    console.log("err " + err.message);
  }
}
`

// loadGo compiles the generated Go next to the harness and runs one case through it.
func loadGo(t *testing.T, src []byte, env map[string]string) string {
	t.Helper()

	return loadGoBatch(t, src, []map[string]string{env})[0]
}

// loadGoBatch feeds every case through a single build of the generated Go.
func loadGoBatch(t *testing.T, src []byte, cases []map[string]string) []string {
	t.Helper()

	dir := t.TempDir()
	generated := string(src)

	if !strings.Contains(generated, "package env\n") {
		t.Fatalf("generated Go does not declare package env:\n%s", generated)
	}

	generated = strings.Replace(generated, "package env\n", "package main\n", 1)

	envFile := filepath.Join(dir, "env.go")
	harnessFile := filepath.Join(dir, "harness.go")

	writeTemp(t, envFile, generated)
	writeTemp(t, harnessFile, goHarness)

	// #nosec G204 -- fixed args, only the temp file paths vary
	cmd := exec.Command("go", "run", envFile, harnessFile)
	cmd.Stdin = strings.NewReader(encodeCases(t, cases))

	stdout, stderr, err := runHarness(cmd)
	if err != nil {
		t.Fatalf("go run: %v\n%s%s", err, stdout, stderr)
	}

	return splitLines(t, stdout, len(cases))
}

// loadTS type-checks the generated TypeScript, compiles it to CommonJS and runs one case through it.
func loadTS(t *testing.T, src []byte, env map[string]string) string {
	t.Helper()

	return loadTSBatch(t, src, []map[string]string{env})[0]
}

// loadTSBatch feeds every case through a single build of the generated TypeScript.
func loadTSBatch(t *testing.T, src []byte, cases []map[string]string) []string {
	t.Helper()

	dir := t.TempDir()
	tsFile := filepath.Join(dir, "env.ts")
	harnessFile := filepath.Join(dir, "harness.js")

	writeTemp(t, tsFile, string(src))
	writeTemp(t, harnessFile, tsHarness)

	// #nosec G204 -- fixed args, only the temp file path varies
	typescript.TSCompile(t, "--module", "commonjs", "--target", "es2020", tsFile)

	// #nosec G204 -- fixed args, only the temp file path varies
	cmd := exec.Command("node", harnessFile, filepath.Join(dir, "env.js"))
	cmd.Stdin = strings.NewReader(encodeCases(t, cases))

	stdout, stderr, err := runHarness(cmd)
	if err != nil {
		t.Fatalf("node: %v\n%s%s", err, stdout, stderr)
	}

	return splitLines(t, stdout, len(cases))
}

// runHarness keeps the harness result and its diagnostics apart, so a warning on
// stderr cannot be mistaken for a result line.
func runHarness(cmd *exec.Cmd) (stdout, stderr string, err error) {
	var out, errBuf bytes.Buffer

	cmd.Stdout = &out
	cmd.Stderr = &errBuf

	err = cmd.Run()

	return out.String(), errBuf.String(), err
}

// encodeCases renders the cases in the harness protocol: one JSON object per line.
func encodeCases(t *testing.T, cases []map[string]string) string {
	t.Helper()

	var b strings.Builder

	for _, c := range cases {
		line, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}

		b.Write(line)
		b.WriteByte('\n')
	}

	return b.String()
}

// splitLines returns exactly want lines, so a harness that stops early is caught.
func splitLines(t *testing.T, out string, want int) []string {
	t.Helper()

	lines := strings.Split(strings.TrimSpace(out), "\n")

	if len(lines) != want {
		t.Fatalf("harness produced %d lines, want %d:\n%s", len(lines), want, out)
	}

	return lines
}

func writeTemp(t *testing.T, path, content string) {
	t.Helper()

	// #nosec G306 -- throwaway file in the test's own temp dir
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// checkOutcome asserts one loader's status and, on failure, its exact message.
func checkOutcome(t *testing.T, lang, wantErr, status, body string) {
	t.Helper()

	if wantErr == "" {
		if status != "ok" {
			t.Errorf("%s failed to load: %q", lang, body)
		}

		return
	}

	if status != "err" {
		t.Errorf("%s loaded %q, want error %q", lang, body, wantErr)
		return
	}

	if body != wantErr {
		t.Errorf("%s error = %q, want %q", lang, body, wantErr)
	}
}

// splitOutcome separates a loader payload into its status and its detail.
func splitOutcome(out string) (string, string) {
	status, detail, _ := strings.Cut(out, " ")

	return status, detail
}

// canonicalValues folds the Go and TypeScript payloads onto one key space, so the
// two spellings of a field (DB_HOST and dbHost) become comparable.
func canonicalValues(t *testing.T, goPayload, tsPayload string) (string, string) {
	t.Helper()

	goObj := decodeObject(t, goPayload)
	tsObj := decodeObject(t, tsPayload)

	keys := make(map[string]bool, len(goObj)+len(tsObj))

	for k := range goObj {
		keys[canonicalKey(k)] = true
	}

	for k := range tsObj {
		keys[canonicalKey(k)] = true
	}

	return renderObject(t, goObj, keys), renderObject(t, tsObj, keys)
}

// renderObject rewrites obj with canonical keys, filling the keys it lacks with null.
func renderObject(t *testing.T, obj map[string]json.RawMessage, keys map[string]bool) string {
	t.Helper()

	out := make(map[string]json.RawMessage, len(keys))

	for k := range keys {
		out[k] = jsonNull
	}

	for k, v := range obj {
		out[canonicalKey(k)] = v
	}

	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

func decodeObject(t *testing.T, payload string) map[string]json.RawMessage {
	t.Helper()

	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &obj); err != nil {
		t.Fatalf("payload is not a JSON object: %v\n%s", err, payload)
	}

	return obj
}

// canonicalKey folds an env key and its generated field name onto one spelling.
func canonicalKey(k string) string {
	return strings.ToLower(strings.ReplaceAll(k, "_", ""))
}
