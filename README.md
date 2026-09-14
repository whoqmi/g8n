<div align="center">

[![CI](https://github.com/reglyph/g8n/actions/workflows/ci.yml/badge.svg)](https://github.com/reglyph/g8n/actions/workflows/ci.yml)
[![Coverage Status](https://coveralls.io/repos/github/reglyph/g8n/badge.svg?branch=master)](https://coveralls.io/github/reglyph/g8n)
![Go version](https://img.shields.io/github/go-mod/go-version/reglyph/g8n)
</div>

![hero.png](assets/hero.png)

```
⚠️ Internal Tool 
This is an internal tool with an unstable API and behavior. 
It is under active development, and breaking changes may occur without notice.

Not recommended for production use until a stable release is tagged. Use at your own risk.
```

Typed environment structure generator for Go based on `.env.schema` file.

Reads the schema, parses it, and generates a self-contained Go file: a typed `Env` struct, a `Load()` function,
validation, and metadata.

## Installation

```bash
# with Homebrew
brew install reglyph/tap/g8n

# or directly from source
go install github.com/reglyph/g8n/cmd/g8n@latest
```

## Usage Example

### 1. Schema file

[example.env.schema](example.env.schema) – a full set of decorators:

```envschema
# @package=config
# @out(path=env.go)

# Public base URL the service is reachable at
# @type=url @required
PUBLIC_URL=

# @type=enum(dev,staging,prod)
# @default=dev
APP_ENV=

# TCP port the HTTP server binds to
# @type=port
# @default=8080
HTTP_PORT=

# @type=int64
# @default=1048576
MAX_UPLOAD_BYTES=

# @type=float64
# @default=0.25
SHUTDOWN_GRACE_RATIO=

# @type=bool
# @default=false
DEBUG=

# @type=email
SUPPORT_EMAIL=

# Connection string for the primary database
# @required @sensitive
DATABASE_URL=

# @type=string
# @default=${PUBLIC_URL}/docs
DOCS_URL=
```

![decorators.png](assets/decorators.png)

### 2. Generation

```bash
# With flags
g8n -schema example.env.schema -out internal/config/env.go

# OR just g8n (uses the @out decorator from the schema)
g8n
```

![usage.png](assets/usage.png)

### 2.1. Overlays

Alongside the schema, `g8n` reads `.env.local` from the schema's directory, plus `.env.<env>` when
`-env <env>` is passed. Overlays are merged on top of the base schema, in that order.

```bash
g8n -schema example.env.schema -env prod -out internal/config/env.go
```

An overlay line without decorators **only overrides the default value**. Everything the base schema
declares — `@type`, `@required`, `@sensitive`, constraints, docs — is kept, so a developer's
git-ignored `.env.local` cannot silently change the generated contract:

```envschema
# .env.schema
# @type=port @required
DB_PORT=5432

# .env.local — keeps @type=port and @required
DB_PORT=6543
```

An overlay entry that *does* carry decorators is a redeclaration: it replaces the base declaration
whole and is reported as a warning, because it changes the generated code, not just a value:

```envschema
# .env.local — replaces the declaration, warned about
# @type=string
DB_PORT=6543
```

New keys in an overlay are appended to the schema; missing overlay files are skipped silently.

![overlays.png](assets/overlays.png)

### 3. Usage in application code

```go
package main

import (
  "fmt"
  "log"

  "project/internal/config"
)

func main() {
  cfg, err := config.Load()
  if err != nil {
    // Error names the offending variable
    log.Fatalf("invalid environment: %v", err)
  }

  fmt.Println("port: ", *cfg.HttpPort)
}
```

## Validators & expansion

```envschema
# @sensitive @required
# @type=string(startsWith=sk-)   # or separately: # @startsWith=sk-
OPENAI_API_KEY=

# @regex=^[a-f0-9]{32}$
API_TOKEN=

# Reference to another variable in a string value:
API_BASE=https://api.example.com
APP_URL=${API_BASE}/v1

# Unresolved reference stays as is (not turned empty).
KEY=${DOES_NOT_EXIST}
```

Expansion rules:

- String‑typed values (`string`, `url`, `email`, `enum`) are expanded – both from environment and defaults. Numeric and
  boolean types are not expanded: `${...}` in their default is a schema‑parsing error.
- `@sensitive` fields and fields with `@regex` are not expanded (the regex is applied to the raw value).
- A default containing `${...}` bypasses static checks; the final value is validated at `Load()` after substitution. For
  `url`/`email`/`enum`, an invalid (including unresolved) result is a `Load()` error; for string, any string is valid,
  so an unresolved reference remains as is.

Static checks during generation:

- Defaults are validated against type (`int`, `bool`, `float64`, `url`, `email`, `enum`, `port range`); `NaN`/`Inf` for
  `float64` and invalid email are schema errors.
- Numeric and boolean defaults are canonicalised to valid Go literals (`08` → `8`, `TRUE` → `true`).
- Two variables that map to the same Go field name (`DB_HOST` and `db_host` → `DbHost`) cause a generation error.

## Runtime semantics

An environment variable is text, so the generated loaders accept exactly the spellings below. Both languages apply the
same rules; a schema-time default is checked against them too, so a value that loads from the environment is also a
value you can write as a default.

| Type                             | Accepted                                                                                                                                                                             | Rejected                                                                                                                       |
|----------------------------------|--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|--------------------------------------------------------------------------------------------------------------------------------|
| `string`, `enum`, `url`, `email` | any text, see the constraints below                                                                                                                                                  | —                                                                                                                              |
| `int`, `int64`                   | optional `+`/`-` and decimal digits (`1`, `-7`, `+0`)                                                                                                                                | underscores (`1_000`), hex (`0x10`), anything fractional                                                                       |
| `float64`                        | a decimal number with an optional exponent (`1`, `-0.5`, `.5`, `1e3`)                                                                                                                | Go source literals (`1_000.5`, `0x1p2`), the non-finite spellings (`NaN`, `Inf`, `-Infinity`), anything out of range (`1e400`) |
| `bool`                           | `1`, `0`, `t`, `T`, `true`, `TRUE`, `True`, `f`, `F`, `false`, `FALSE`, `False`                                                                                                      | `yes`, `no`, `on`, `off`, `2`                                                                                                  |
| `port`                           | an integer from `1` to `65535`                                                                                                                                                       | `0`, `65536`, `-1`                                                                                                             |
| `url`                            | an absolute URL (`http://h`, `mailto:a@b`, `file:///x`); `http`/`https`/`ws`/`wss`/`ftp` also need a host, the port must be at most `65535`, and percent escapes must be well formed | relative references (`/x`, `//h/p`), `http://`, `http://h:99999`, `http://h/%`                                                 |
| `email`                          | an `@` that is not the first character, followed later by a `.`                                                                                                                      | a value without both                                                                                                           |

An empty value (`KEY=`) reads as "not set" in both languages, so there is no way to pass an explicitly empty string.

**One deliberate asymmetry.** Go holds the full `int64` range, while TypeScript represents `int64` as a `number`. A
value above `9007199254740991` (2^53−1) cannot be held exactly, so the TypeScript loader throws instead of silently
loading a different number. A schema shared between both languages must stay inside that range; a Go-only schema does
not have to.

## Field naming

Env keys are converted to Go identifiers with `naming.GoFieldName`: non‑alphanumeric characters split words, every word
is capitalised (`APP_ENV` → `AppEnv`, `FEATURE_V_2` → `FeatureV2`). Decorative prefixes are not stripped. When the
package name is derived from the output directory it is sanitised, prefixed with `env_` if it starts with a digit, and
a directory that would yield a Go keyword is rejected.

## JSON Schema

With `-json <path>`, `g8n` emits a JSON Schema draft-07 document instead of Go code:

```bash
g8n -schema example.env.schema -json internal/config/env.schema.json
```

The document declares an `object` with one property per variable: `type`, optional `description` (from `@docs`),
`default`, `enum` (from `@type=enum(...)`), `format` (`uri` for `url`, `email` for `email`), `pattern` (from `@regex`)
and numeric `minimum`/`maximum` bounds (for `port`). Variables marked `@required` are listed in `required`.

## TypeScript (experimental)

With `-lang ts`, `g8n` emits a self-contained TypeScript file instead of Go code:

```bash
g8n -schema example.env.schema -lang ts -out internal/config/env.ts
```

The generated file exports an `Env` interface, a `Load()` / `LoadFrom()` pair and the same validation and
metadata as the Go output. Differences from the Go generator:

- there is no package concept — `-package` / `@package` are ignored (a warning is printed)
- `LoadFrom()` takes a `Record<string, string | undefined>` instead of a `[]string`
- conversion helpers mirror Go's `strconv` semantics (`parseIntStrict`, `parseBoolStrict`, `parseFloatStrict`),
  including `Inf` / `NaN` handling
- regexes are compiled with `new RegExp` — RE2-only constructs (e.g. `(?P<name>)`) are not supported and
  produce a generation warning

The TypeScript API is experimental and may change. `tsc --strict` is verified in CI (job `ts-smoke`) and in the test
suite, both with an explicit `--target es2020`: the generated file uses `Set`, `Number.parseInt` and
`Array.prototype.includes`, and without a target `tsc` falls back to ES5 and rejects them.

## License

MIT – see [LICENSE](LICENSE).