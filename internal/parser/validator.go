package parser

import (
	"fmt"
	"slices"
	"strings"

	"github.com/reglyph/g8n/internal/spec"
)

func validateDefault(f *Field) error {
	if !f.HasDefault {
		return nil
	}

	ctx := fmt.Sprintf("variable %s", f.Key)

	if strings.Contains(f.Default, "${") {
		if f.Kind.IsStringLike() {
			return nil
		}

		return fmt.Errorf("%s: default %q contains a ${...} reference, which is only supported for string-like types", ctx, f.Default)
	}

	if f.Kind == spec.KindEnum {
		if f.Default != "" && !slices.Contains(f.Enum, f.Default) {
			return fmt.Errorf("%s: default %q is not one of the allowed values %v", ctx, f.Default, f.Enum)
		}

		return nil
	}

	if err := f.Kind.ValidateLiteral(f.Default); err != nil {
		return fmt.Errorf("%s: %w", ctx, err)
	}

	return nil
}

func validateConstraints(f *Field) error {
	if err := validateConstraintKinds(f); err != nil {
		return err
	}

	for _, c := range BuildConstraints(f) {
		if err := c.Validate(f); err != nil {
			return fmt.Errorf("%s: %w", c.Name(), err)
		}
	}

	if !f.HasDefault || strings.Contains(f.Default, "${") {
		return nil
	}

	for _, c := range BuildConstraints(f) {
		if err := c.ValidateDefault(f); err != nil {
			return fmt.Errorf("%s: %w", c.Name(), err)
		}
	}

	return nil
}

// validateConstraintKinds rejects constraints on kinds that cannot carry them,
// independently of the order the decorators were declared in.
func validateConstraintKinds(f *Field) error {
	if f.StartsWith == "" && !f.HasRegex() {
		return nil
	}

	if !f.Kind.IsConstrainable() {
		return fmt.Errorf("variable %s: @startsWith and @regex are only supported for string-like types, not %s", f.Key, f.Kind)
	}

	return nil
}
