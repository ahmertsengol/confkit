# Changelog

## v0.1.3 - 2026-07-11

- Reject generated list defaults that contain the configured list separator.
- Normalize multiline Markdown table cells generated from defaults and descriptions.

## v0.1.2 - 2026-07-11

- Validate default values before generating `.env.example` or Markdown docs.
- Quote generated `.env.example` values when needed so they can be read back.

## v0.1.1 - 2026-07-11

- Lowered the module Go version to `1.21`.
- Added typed custom validators for int, float, bool, duration, enum, and list fields.
- Made strict-mode unconfigured field errors deterministic.
- Fixed generated defaults for list fields with custom separators.
- Updated examples to prefer tagless struct mapping with strict contracts.

## v0.1.0 - 2026-07-11

- Initial `confkit` package with typed config contracts.
- Added env, dotenv, and map sources with deterministic precedence.
- Added string, int, float, bool, duration, enum, and list fields.
- Added aggregate configuration errors with secret redaction.
- Added `.env.example` and Markdown documentation generation.
