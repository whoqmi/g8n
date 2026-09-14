package parser

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

var varKeyRx = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)

const (
	scannerInitialBufferSize = 64 * 1024
	scannerMaxTokenSize      = 1024 * 1024
)

// ParseFiles parses the base schema and merges the given overlay files on top of it.
// Missing overlay files are silently skipped.
func ParseFiles(base string, overlays ...string) (*Schema, error) {
	s, err := ParseFile(base)
	if err != nil {
		return nil, err
	}

	for _, overlay := range overlays {
		if overlay == "" {
			continue
		}

		o, err := ParseFile(overlay)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}

			return nil, err
		}

		s.Warnings = append(s.Warnings, o.Warnings...)
		s.Warnings = append(s.Warnings, redeclarationWarnings(overlay, s, o)...)

		if o.Package != "" || o.OutPath != "" {
			s.Warnings = append(s.Warnings, fmt.Sprintf("envschema %s: @package/@out are ignored in overlay files; configure them in the base schema instead", overlay))
		}

		Merge(s, o)
	}

	return s, nil
}

// redeclarationWarnings reports overlay fields that carry decorators and therefore
// replace the base declaration instead of only overriding its default.
func redeclarationWarnings(overlay string, base, o *Schema) []string {
	var out []string

	for _, f := range o.Fields {
		if !f.HasDecorators {
			continue
		}

		if prev := base.FieldByKey(f.Key); prev != nil {
			out = append(out, fmt.Sprintf("envschema %s: variable %q redeclares decorators and replaces the declaration on line %d of the base schema", overlay, f.Key, prev.Line))
		}
	}

	return out
}

// Merge applies the fields of src on top of dst. A plain value line only overrides
// the default of a matching field; a redeclaration with decorators replaces it whole.
func Merge(dst, src *Schema) {
	for _, f := range src.Fields {
		merged := false

		for i, exist := range dst.Fields {
			if exist.Key == f.Key {
				mergeField(dst.Fields[i], f)

				merged = true

				break
			}
		}

		if !merged {
			dst.Fields = append(dst.Fields, f)
		}
	}
}

func mergeField(dst, src *Field) {
	if src.HasDecorators {
		*dst = *src

		return
	}

	dst.Default = src.Default
	dst.HasDefault = src.HasDefault
}

// ParseFile parses the schema file at the given path.
func ParseFile(path string) (*Schema, error) {
	// #nosec G304 -- path is provided by the caller
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return ParseString(path, string(data))
}

// ParseString parses the given schema source. source is only used for
// error and warning messages and may be empty.
func ParseString(source, src string) (*Schema, error) {
	s := &Schema{SourcePath: source}

	currentLine := 0
	appendWarning := func(msg string, args ...any) {
		location := ""

		if source != "" {
			location = " " + source
		}

		s.Warnings = append(s.Warnings, fmt.Sprintf("envschema%s:%d: %s", location, currentLine, fmt.Sprintf(msg, args...)))
	}

	appendError := func(lineNo int, err error) error {
		location := ""
		if source != "" {
			location = " " + source
		}

		return fmt.Errorf("envschema%s:%d: %w", location, lineNo, err)
	}

	scanner := bufio.NewScanner(strings.NewReader(src))
	scanner.Buffer(make([]byte, 0, scannerInitialBufferSize), scannerMaxTokenSize)

	var pending []string

	lineNo := 0

	for scanner.Scan() {
		lineNo++
		currentLine = lineNo

		raw := strings.TrimRight(scanner.Text(), "\r")
		trimmed := strings.TrimSpace(raw)

		switch {
		case trimmed == "":
			pending = pending[:0]

		case isComment(trimmed):
			body := strings.TrimLeft(trimmed, "#")
			body = strings.TrimSpace(body)

			if isSeparator(body) {
				pending = pending[:0]
				continue
			}

			if isRootDecorator(body) {
				parseRootDecorators(s, body, appendWarning)
				continue
			}

			pending = append(pending, body)

		default:
			if err := parseFieldLine(s, pending, trimmed, lineNo, appendWarning, appendError); err != nil {
				return nil, err
			}

			pending = pending[:0]
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return s, nil
}

func parseFieldLine(s *Schema, pending []string, line string, lineNo int, warn warnf, fail failf) error {
	m := varKeyRx.FindStringSubmatch(line)
	if m == nil {
		return fail(lineNo, errors.New("expected KEY=VALUE"))
	}

	k, v := m[1], m[2]
	f := &Field{Key: k, Default: v, Line: lineNo}

	if v != "" {
		f.HasDefault = true
	}

	if err := applyCommentBlock(s, pending, f, warn); err != nil {
		return fail(lineNo, err)
	}

	if prev := s.FieldByKey(k); prev != nil {
		warn("var %q is already present on line %d", k, prev.Line)
		return nil
	}

	if f.Sensitive && f.HasDefault {
		warn("variable %q sensitive and declares a default value", k)

		f.HasDefault = false
		f.Default = ""
	}

	if err := validateDefault(f); err != nil {
		return fail(lineNo, err)
	}

	if err := validateConstraints(f); err != nil {
		return fail(lineNo, err)
	}

	s.Fields = append(s.Fields, f)

	return nil
}
