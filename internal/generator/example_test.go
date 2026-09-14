package generator_test

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/reglyph/g8n/internal/generator/golang"
	"github.com/reglyph/g8n/internal/generator/typescript"
	"github.com/reglyph/g8n/internal/parser"
)

// TestExampleSchemaGeneratesValidCode dogfoods the committed example schema the
// way a user would: parse it, generate both languages, then compile the results.
func TestExampleSchemaGeneratesValidCode(t *testing.T) {
	s, err := parser.ParseFile("../../example.env.schema")
	if err != nil {
		t.Fatal(err)
	}

	if len(s.Warnings) != 0 {
		t.Errorf("example schema must parse without warnings, got %v", s.Warnings)
	}

	goSrc, err := golang.Generate(s)
	if err != nil {
		t.Fatalf("go: %v", err)
	}

	buildGo(t, goSrc)

	tsSrc, err := typescript.Generate(s)
	if err != nil {
		t.Fatalf("ts: %v", err)
	}

	tsFile := filepath.Join(t.TempDir(), "env.ts")

	writeTemp(t, tsFile, string(tsSrc))

	typescript.TSCompile(t, "--strict", "--noEmit", "--target", "es2020", tsFile)
}

// buildGo compiles the generated package the way a user's module would.
func buildGo(t *testing.T, src []byte) {
	t.Helper()

	dir := t.TempDir()
	file := filepath.Join(dir, "env.go")

	writeTemp(t, file, string(src))

	// #nosec G204 -- fixed args, only the temp file path varies
	out, err := exec.Command("go", "build", file).CombinedOutput()
	if err != nil {
		t.Fatalf("generated Go does not compile: %v\n%s\n%s", err, out, src)
	}
}
