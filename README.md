# confkit

[![CI](https://github.com/ahmertsengol/confkit/actions/workflows/ci.yml/badge.svg)](https://github.com/ahmertsengol/confkit/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/ahmertsengol/confkit.svg)](https://pkg.go.dev/github.com/ahmertsengol/confkit)

Typed, validated, secret-safe configuration contracts for Go services.

`confkit` turns scattered `os.Getenv` calls into one startup contract:

- load typed structs
- validate before the service starts
- redact secrets in errors and generated output
- generate `.env.example` and Markdown docs from the same source

It is not trying to replace Viper or Koanf as a full configuration system. It is
for teams that want an env-first contract: define what your service needs,
validate it at startup, and keep docs/examples in sync with code.

```go
package main

import (
	"log"

	conf "github.com/ahmertsengol/confkit"
)

type Config struct {
	Port        int    `conf:"PORT"`
	DatabaseURL string `conf:"DATABASE_URL"`
	JWTSecret   string `conf:"JWT_SECRET"`
	Env         string `conf:"ENV"`
}

func main() {
	cfg, err := conf.Load[Config](conf.Contract(
		conf.Int("PORT").Default(8080).Min(1).Max(65535).Description("HTTP server port"),
		conf.String("DATABASE_URL").Required().URL().Description("Primary database connection URL"),
		conf.String("JWT_SECRET").Required().Min(32).Secret().Description("JWT signing secret"),
		conf.Enum("ENV", "development", "staging", "production").Default("development"),
	), conf.WithDotEnv(".env"))
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("starting %s service on port %d", cfg.Env, cfg.Port)
}
```

## Why

Broken configuration usually appears late: during deploy, after boot, or inside
a request path. `confkit` moves those failures to startup and makes the fix
obvious.

```txt
Invalid configuration:

DATABASE_URL
  Required environment variable is missing.

PORT
  Expected integer, got "abc".

JWT_SECRET
  Must be at least 32 characters. Current value: [REDACTED].
```

## What makes it different

| Need | Typical tool | confkit's focus |
|---|---|---|
| Many config backends and formats | Viper / Koanf | Keep using those when you need them |
| Struct tags from env | envconfig / caarlos0/env | Simpler for basic env loading |
| Dotenv loading | godotenv | Good for loading `.env` into the process |
| Startup config contract | confkit | Validate, type, redact, and document service config |

Use `confkit` when you want your configuration to behave like a small schema:
required keys, defaults, validation rules, secret redaction, and generated docs.

## Install

```bash
go get github.com/ahmertsengol/confkit
```

## Simple env loading

For small programs, use struct tags directly:

```go
type Config struct {
	Port        int    `conf:"PORT"`
	ServiceName string // SERVICE_NAME
	Debug       bool   `conf:"DEBUG"`
}

cfg, err := conf.LoadEnv[Config]()
```

If a field does not have a `conf` tag, `confkit` maps the field name to
screaming snake case.

## Sources and precedence

`Load` uses deterministic precedence:

```txt
defaults < dotenv files < process environment < explicit sources
```

Explicit sources are useful in tests:

```go
cfg, err := conf.Load[Config](
	contract,
	conf.WithSource(conf.MapSource(map[string]string{
		"PORT": "3000",
	})),
)
```

`WithDotEnv(".env")` ignores a missing file, which keeps production deployments
from depending on local development files. Use `WithRequiredDotEnv(path)` when a
file must exist.

## Generate `.env.example`

```go
contract := conf.Contract(
	conf.Int("PORT").Default(8080).Description("HTTP server port"),
	conf.String("DATABASE_URL").Required().URL().Description("Primary database connection URL"),
	conf.String("JWT_SECRET").Required().Secret().Description("JWT signing secret"),
)

_ = conf.WriteExample(contract, os.Stdout)
```

Output:

```env
# HTTP server port
PORT=8080

# Primary database connection URL
DATABASE_URL=

# JWT signing secret
JWT_SECRET=
```

## Generate Markdown docs

```go
_ = conf.WriteMarkdown(contract, os.Stdout)
```

```md
| Key | Type | Required | Default | Secret | Description |
|---|---|---|---|---|---|
| PORT | int | no | 8080 | no | HTTP server port |
```

## Supported fields

- `String`
- `Int`
- `Float`
- `Bool`
- `Duration`
- `Enum`
- `List`

Common modifiers:

- `Required`
- `Optional`
- `Default`
- `Secret`
- `Desc`

Common validators:

- `Min`
- `Max`
- `Regex`
- `URL`
- `Email`
- `Hostname`
- `IP`
- `NonEmpty`
- enum membership through `Enum`

## Safety defaults

- Missing `.env` files are ignored by `WithDotEnv`.
- Use `WithRequiredDotEnv` for strict file loading.
- Invalid contracts return aggregate errors instead of panicking.
- Duplicate contract keys and duplicate struct mappings are rejected.
- Secret fields are redacted in errors and generated defaults.

## Project status

`confkit` is library-first. Remote providers, hot reload, Vault, Consul, and
Kubernetes integrations are intentionally outside the first release surface.
