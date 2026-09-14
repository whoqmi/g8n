package generator_test

import (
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
			{name: "bad int64", env: map[string]string{"API_KEY": "x", "MAX_UPLOAD_BYTES": "abc"},
				errGo: `env: MAX_UPLOAD_BYTES: value "abc" is not an int64: strconv.ParseInt: parsing "abc": invalid syntax`,
				errTS: `env: MAX_UPLOAD_BYTES: value "abc" is not an int64`},
			{name: "bad float", env: map[string]string{"API_KEY": "x", "JITTER": "abc"},
				errGo: `env: JITTER: value "abc" is not a float64: strconv.ParseFloat: parsing "abc": invalid syntax`,
				errTS: `env: JITTER: value "abc" is not a float64`},
			{name: "inf float", env: map[string]string{"API_KEY": "x", "JITTER": "Inf"},
				values: `{"adminemail":null,"apikey":"x","apiurl":"http://localhost","appenv":"dev",` +
					`"appurl":"${DB_HOST}-primary","dbhost":"db","dbport":5432,"debug":false,` +
					`"greeting":"hello","jitter":"Inf","maxuploadbytes":1048576,"optionalnodefault":null}`},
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
				errGo: `env: RATIO: value "x" is not a float64: strconv.ParseFloat: parsing "x": invalid syntax`,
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
					statusGo, bodyGo := splitOutcome(t, loadGo(t, goSrc, sc.env))
					statusTS, bodyTS := splitOutcome(t, loadTS(t, tsSrc, sc.env))

					if statusGo != statusTS {
						t.Fatalf("outcome differs: go %s %q, ts %s %q", statusGo, bodyGo, statusTS, bodyTS)
					}

					if sc.errGo != "" {
						if bodyGo != sc.errGo {
							t.Errorf("go error = %q, want %q", bodyGo, sc.errGo)
						}

						if bodyTS != sc.errTS {
							t.Errorf("ts error = %q, want %q", bodyTS, sc.errTS)
						}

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

// goHarness dumps the loaded Env as a JSON object keyed by the env tag.
const goHarness = `package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
)

func main() {
	e, err := LoadFrom(os.Args[1:])
	if err != nil {
		fmt.Println("err " + err.Error())
		return
	}

	fmt.Println("ok " + dump(e))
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

// finiteFloat spells out the values encoding/json refuses to encode.
func finiteFloat(f float64) any {
	switch {
	case math.IsInf(f, 1):
		return "Inf"
	case math.IsInf(f, -1):
		return "-Inf"
	case math.IsNaN(f):
		return "NaN"
	default:
		return f
	}
}
`

// tsHarness mirrors goHarness so both payloads are directly comparable.
const tsHarness = `const m = require(process.argv[1]);
const env = JSON.parse(process.argv[2]);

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

try {
  console.log("ok " + dump(m.LoadFrom(env)));
} catch (e) {
  console.log("err " + e.message);
}
`

// loadGo compiles the generated Go next to the harness and runs them together.
func loadGo(t *testing.T, src []byte, env map[string]string) string {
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

	args := append([]string{"run", envFile, harnessFile}, envArgs(env)...)

	// #nosec G204 -- args are the test's own env pairs
	out, err := exec.Command("go", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("go run: %v\n%s", err, out)
	}

	return strings.TrimSpace(string(out))
}

// loadTS type-checks the generated TypeScript, compiles it to CommonJS and runs the loader in node.
func loadTS(t *testing.T, src []byte, env map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	tsFile := filepath.Join(dir, "env.ts")

	writeTemp(t, tsFile, string(src))

	// #nosec G204 -- fixed args, only the temp file path varies
	typescript.TSCompile(t, "--module", "commonjs", "--target", "es2020", tsFile)

	envJSON, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}

	// #nosec G204 -- fixed args, only the temp file path and env JSON vary
	cmd := exec.Command("node", "-e", tsHarness, filepath.Join(dir, "env.js"), string(envJSON))

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}

	return strings.TrimSpace(string(out))
}

func writeTemp(t *testing.T, path, content string) {
	t.Helper()

	// #nosec G306 -- throwaway file in the test's own temp dir
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func envArgs(env map[string]string) []string {
	args := make([]string, 0, len(env))

	for k, v := range env {
		args = append(args, k+"="+v)
	}

	return args
}

// splitOutcome separates a loader payload into its status and its detail.
func splitOutcome(t *testing.T, out string) (string, string) {
	t.Helper()

	for _, status := range []string{"ok", "err"} {
		if strings.HasPrefix(out, status+" ") {
			return status, strings.TrimPrefix(out, status+" ")
		}
	}

	t.Fatalf("unexpected loader output %q", out)

	return "", ""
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
