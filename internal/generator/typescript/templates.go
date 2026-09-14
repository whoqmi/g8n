package typescript

const expandHelperSource = `const envVarRefRx = /\$\{[A-Za-z_][A-Za-z0-9_]*\}/g;

function expandVars(s: string, m: Record<string, string | undefined>): string {
  return s.replace(envVarRefRx, (ref) => {
    const v = m[ref.slice(2, -1)];

    if (v !== undefined && v !== "") {
      return v;
    }

    return ref;
  });
}
`

const parseIntStrictSource = `function parseIntStrict(value: string): number | null {
  if (!/^[+-]?\d+$/.test(value)) {
    return null;
  }

  return Number.parseInt(value, 10);
}
`

const parseBoolStrictSource = `function parseBoolStrict(value: string): boolean | null {
  if (value === "1" || value === "t" || value === "T" ||
    value === "true" || value === "TRUE" || value === "True") {
    return true;
  }

  if (value === "0" || value === "f" || value === "F" ||
    value === "false" || value === "FALSE" || value === "False") {
    return false;
  }

  return null;
}
`

const isValidURLSource = `function isValidUrl(value: string): boolean {
  // A stray percent escape is malformed, though the URL constructor lets it through.
  if (/%(?![0-9A-Fa-f]{2})/.test(value)) {
    return false;
  }

  try {
    new URL(value);
    return true;
  } catch {
    return false;
  }
}
`
