package confkit_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	conf "github.com/ahmertsengol/confkit"
)

type serviceConfig struct {
	Port        int           `conf:"PORT"`
	DatabaseURL string        `conf:"DATABASE_URL"`
	JWTSecret   string        `conf:"JWT_SECRET"`
	Env         string        `conf:"ENV"`
	Timeout     time.Duration `conf:"TIMEOUT"`
	Hosts       []string      `conf:"HOSTS"`
	Debug       bool          `conf:"DEBUG"`
	Ratio       float64       `conf:"RATIO"`
}

func serviceContract() *conf.ConfigContract {
	return conf.Contract(
		conf.Int("PORT").Default(8080).Min(1).Max(65535).Desc("HTTP server port"),
		conf.String("DATABASE_URL").Required().URL().Desc("Primary database connection URL"),
		conf.String("JWT_SECRET").Required().Min(32).Secret().Desc("JWT signing secret"),
		conf.Enum("ENV", "development", "staging", "production").Default("development"),
		conf.Duration("TIMEOUT").Default(5*time.Second).Min(time.Second).Max(time.Minute),
		conf.List("HOSTS").Default([]string{"127.0.0.1"}).Min(1),
		conf.Bool("DEBUG").Default(false),
		conf.Float("RATIO").Default(0.5).Min(0).Max(1),
	)
}

func TestLoadParsesValidatesAndDefaultsTypedConfig(t *testing.T) {
	clearEnv(t, "PORT", "DATABASE_URL", "JWT_SECRET", "ENV", "TIMEOUT", "HOSTS", "DEBUG", "RATIO")

	cfg, err := conf.Load[serviceConfig](
		serviceContract(),
		conf.WithSource(conf.MapSource(map[string]string{
			"DATABASE_URL": "https://db.example.com/app",
			"JWT_SECRET":   strings.Repeat("x", 32),
			"HOSTS":        "api, worker",
			"DEBUG":        "true",
		})),
	)

	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.Port != 8080 {
		t.Fatalf("expected default port 8080, got %d", cfg.Port)
	}
	if cfg.DatabaseURL != "https://db.example.com/app" {
		t.Fatalf("unexpected database url: %q", cfg.DatabaseURL)
	}
	if cfg.Env != "development" {
		t.Fatalf("expected default env development, got %q", cfg.Env)
	}
	if cfg.Timeout != 5*time.Second {
		t.Fatalf("expected default timeout 5s, got %s", cfg.Timeout)
	}
	if got := strings.Join(cfg.Hosts, "|"); got != "api|worker" {
		t.Fatalf("expected trimmed hosts, got %q", got)
	}
	if !cfg.Debug {
		t.Fatal("expected debug true")
	}
	if cfg.Ratio != 0.5 {
		t.Fatalf("expected default ratio 0.5, got %f", cfg.Ratio)
	}
}

func TestLoadAggregatesIssuesAndRedactsSecrets(t *testing.T) {
	clearEnv(t, "PORT", "DATABASE_URL", "JWT_SECRET", "ENV", "TIMEOUT", "HOSTS", "DEBUG", "RATIO")

	_, err := conf.Load[serviceConfig](
		serviceContract(),
		conf.WithSource(conf.MapSource(map[string]string{
			"PORT":       "abc",
			"JWT_SECRET": "short-secret",
			"ENV":        "qa",
			"RATIO":      "2",
		})),
	)

	if err == nil {
		t.Fatal("expected validation error")
	}
	var configErr *conf.Error
	if !errors.As(err, &configErr) {
		t.Fatalf("expected *conf.Error, got %T", err)
	}
	if len(configErr.Issues) != 5 {
		t.Fatalf("expected 5 issues, got %d: %#v", len(configErr.Issues), configErr.Issues)
	}
	wantCodes := []string{"invalid_type", "required", "min", "invalid_enum", "max"}
	for i, want := range wantCodes {
		if configErr.Issues[i].Code != want {
			t.Fatalf("issue %d code: want %q got %q", i, want, configErr.Issues[i].Code)
		}
	}
	text := err.Error()
	for _, fragment := range []string{
		"Invalid configuration:",
		"PORT",
		`Expected integer, got "abc".`,
		"DATABASE_URL",
		"Required environment variable is missing.",
		"JWT_SECRET",
		"[REDACTED]",
		"ENV",
		`Expected one of development, staging, production, got "qa".`,
	} {
		if !strings.Contains(text, fragment) {
			t.Fatalf("error text missing %q:\n%s", fragment, text)
		}
	}
	if strings.Contains(text, "short-secret") {
		t.Fatalf("secret value leaked in error:\n%s", text)
	}
}

func TestLoadEnvUsesTagsAndScreamingSnakeFallback(t *testing.T) {
	type simpleConfig struct {
		Port        int    `conf:"PORT"`
		ServiceName string // SERVICE_NAME
		Debug       bool   `conf:"DEBUG"`
	}

	t.Setenv("PORT", "3000")
	t.Setenv("SERVICE_NAME", "billing-api")
	t.Setenv("DEBUG", "true")

	cfg, err := conf.LoadEnv[simpleConfig]()
	if err != nil {
		t.Fatalf("LoadEnv returned error: %v", err)
	}
	if cfg.Port != 3000 || cfg.ServiceName != "billing-api" || !cfg.Debug {
		t.Fatalf("unexpected config: %#v", cfg)
	}
}

func TestSourcePrecedenceDotEnvThenOSEnvThenExplicitSource(t *testing.T) {
	type config struct {
		Port int `conf:"PORT"`
	}

	dir := t.TempDir()
	dotenvPath := dir + "/.env"
	if err := os.WriteFile(dotenvPath, []byte("PORT=1000\n"), 0o600); err != nil {
		t.Fatalf("write dotenv fixture: %v", err)
	}
	t.Setenv("PORT", "2000")

	cfg, err := conf.Load[config](
		conf.Contract(conf.Int("PORT").Required()),
		conf.WithDotEnv(dotenvPath),
		conf.WithSource(conf.MapSource(map[string]string{"PORT": "3000"})),
	)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.Port != 3000 {
		t.Fatalf("expected explicit source to win, got %d", cfg.Port)
	}
}

func TestDotEnvSupportsExportQuotesEscapesAndComments(t *testing.T) {
	type config struct {
		Host     string `conf:"HOST"`
		Password string `conf:"PASSWORD"`
		Mode     string `conf:"MODE"`
	}

	dir := t.TempDir()
	dotenvPath := dir + "/.env"
	content := strings.Join([]string{
		`export HOST="api.example.com" # inline comment`,
		`PASSWORD='pa#ss word'`,
		`MODE=production`,
		`IGNORED_LINE`,
		``,
	}, "\n")
	if err := os.WriteFile(dotenvPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write dotenv fixture: %v", err)
	}

	cfg, err := conf.Load[config](
		conf.Contract(
			conf.String("HOST").Required(),
			conf.String("PASSWORD").Required().Secret(),
			conf.String("MODE").Required(),
		),
		conf.WithDotEnv(dotenvPath),
	)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.Host != "api.example.com" || cfg.Password != "pa#ss word" || cfg.Mode != "production" {
		t.Fatalf("unexpected config: %#v", cfg)
	}
}

func TestMissingDotEnvIsIgnoredUnlessRequired(t *testing.T) {
	type config struct {
		Port int `conf:"PORT"`
	}

	cfg, err := conf.Load[config](
		conf.Contract(conf.Int("PORT").Default(8080)),
		conf.WithDotEnv(t.TempDir()+"/missing.env"),
	)
	if err != nil {
		t.Fatalf("optional dotenv returned error: %v", err)
	}
	if cfg.Port != 8080 {
		t.Fatalf("expected default port, got %d", cfg.Port)
	}

	_, err = conf.Load[config](
		conf.Contract(conf.Int("PORT").Default(8080)),
		conf.WithRequiredDotEnv(t.TempDir()+"/missing.env"),
	)
	if err == nil {
		t.Fatal("expected required dotenv error")
	}
}

func TestContractValidationCatchesDuplicateEmptyAndInvalidRegex(t *testing.T) {
	type config struct {
		Port int    `conf:"PORT"`
		Name string `conf:"NAME"`
	}

	_, err := conf.Load[config](conf.Contract(
		conf.Int(""),
		conf.Int("PORT"),
		conf.String("PORT"),
		conf.String("NAME").Regex("["),
	))
	if err == nil {
		t.Fatal("expected contract validation error")
	}
	var configErr *conf.Error
	if !errors.As(err, &configErr) {
		t.Fatalf("expected *conf.Error, got %T", err)
	}
	wantCodes := []string{"invalid_contract", "duplicate_key", "invalid_regex"}
	if len(configErr.Issues) != len(wantCodes) {
		t.Fatalf("expected %d issues, got %#v", len(wantCodes), configErr.Issues)
	}
	for i, want := range wantCodes {
		if configErr.Issues[i].Code != want {
			t.Fatalf("issue %d code: want %q got %q", i, want, configErr.Issues[i].Code)
		}
	}
}

func TestDuplicateStructMappingReturnsExplicitIssue(t *testing.T) {
	type config struct {
		PortA int `conf:"PORT"`
		PortB int `conf:"PORT"`
	}

	_, err := conf.Load[config](conf.Contract(conf.Int("PORT").Default(8080)))
	if err == nil {
		t.Fatal("expected duplicate struct mapping error")
	}
	var configErr *conf.Error
	if !errors.As(err, &configErr) {
		t.Fatalf("expected *conf.Error, got %T", err)
	}
	if len(configErr.Issues) != 1 {
		t.Fatalf("expected one issue, got %#v", configErr.Issues)
	}
	if issue := configErr.Issues[0]; issue.Key != "PORT" || issue.Code != "duplicate_key" {
		t.Fatalf("unexpected issue: %#v", issue)
	}
}

func TestHighValueStringValidators(t *testing.T) {
	type config struct {
		Email string `conf:"EMAIL"`
		Host  string `conf:"HOST"`
		IP    string `conf:"IP"`
		Name  string `conf:"NAME"`
	}

	_, err := conf.Load[config](
		conf.Contract(
			conf.String("EMAIL").Required().Email(),
			conf.String("HOST").Required().Hostname(),
			conf.String("IP").Required().IP(),
			conf.String("NAME").Required().NonEmpty(),
		),
		conf.WithSource(conf.MapSource(map[string]string{
			"EMAIL": "not-email",
			"HOST":  "-bad-host",
			"IP":    "999.1.1.1",
			"NAME":  "   ",
		})),
	)
	if err == nil {
		t.Fatal("expected validator errors")
	}
	var configErr *conf.Error
	if !errors.As(err, &configErr) {
		t.Fatalf("expected *conf.Error, got %T", err)
	}
	wantCodes := []string{"invalid_email", "invalid_hostname", "invalid_ip", "non_empty"}
	for i, want := range wantCodes {
		if configErr.Issues[i].Code != want {
			t.Fatalf("issue %d code: want %q got %q", i, want, configErr.Issues[i].Code)
		}
	}
}

func TestCustomValidatorCanAddDomainRules(t *testing.T) {
	type config struct {
		Region string `conf:"REGION"`
	}

	_, err := conf.Load[config](
		conf.Contract(
			conf.String("REGION").Required().Validate("invalid_region", "Must be an AWS eu region.", func(value string) bool {
				return strings.HasPrefix(value, "eu-")
			}),
		),
		conf.WithSource(conf.MapSource(map[string]string{"REGION": "us-east-1"})),
	)
	if err == nil {
		t.Fatal("expected custom validation error")
	}
	var configErr *conf.Error
	if !errors.As(err, &configErr) {
		t.Fatalf("expected *conf.Error, got %T", err)
	}
	if issue := configErr.Issues[0]; issue.Key != "REGION" || issue.Code != "invalid_region" || issue.Message != "Must be an AWS eu region." {
		t.Fatalf("unexpected issue: %#v", issue)
	}
}

func TestUnknownContractFieldReturnsExplicitIssue(t *testing.T) {
	clearEnv(t, "PORT", "MISSING_FIELD")

	type config struct {
		Port int `conf:"PORT"`
	}

	_, err := conf.Load[config](
		conf.Contract(
			conf.Int("PORT").Default(8080),
			conf.String("MISSING_FIELD").Required(),
		),
		conf.WithSource(conf.MapSource(map[string]string{
			"MISSING_FIELD": "value",
		})),
	)

	if err == nil {
		t.Fatal("expected unknown field error")
	}
	var configErr *conf.Error
	if !errors.As(err, &configErr) {
		t.Fatalf("expected *conf.Error, got %T", err)
	}
	if len(configErr.Issues) != 1 {
		t.Fatalf("expected one issue, got %#v", configErr.Issues)
	}
	if issue := configErr.Issues[0]; issue.Key != "MISSING_FIELD" || issue.Code != "unknown_field" {
		t.Fatalf("unexpected issue: %#v", issue)
	}
}

func TestStrictRejectsStructFieldsMissingFromContract(t *testing.T) {
	type config struct {
		Port        int    `conf:"PORT"`
		DatabaseURL string `conf:"DATABASE_URL"`
	}

	_, err := conf.Load[config](
		conf.Contract(conf.Int("PORT").Default(8080)).Strict(),
	)
	if err == nil {
		t.Fatal("expected strict contract error")
	}
	var configErr *conf.Error
	if !errors.As(err, &configErr) {
		t.Fatalf("expected *conf.Error, got %T", err)
	}
	if len(configErr.Issues) != 1 {
		t.Fatalf("expected one issue, got %#v", configErr.Issues)
	}
	if issue := configErr.Issues[0]; issue.Key != "DATABASE_URL" || issue.Code != "unconfigured_field" {
		t.Fatalf("unexpected issue: %#v", issue)
	}
}

func clearEnv(t *testing.T, keys ...string) {
	t.Helper()
	for _, key := range keys {
		value, ok := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("unset %s: %v", key, err)
		}
		t.Cleanup(func() {
			if ok {
				_ = os.Setenv(key, value)
				return
			}
			_ = os.Unsetenv(key)
		})
	}
}

func TestWriteExampleAndMarkdownUseContractMetadata(t *testing.T) {
	contract := conf.Contract(
		conf.Int("PORT").Default(8080).Desc("HTTP server port"),
		conf.String("DATABASE_URL").Required().URL().Desc("Primary database connection URL"),
		conf.String("JWT_SECRET").Required().Secret().Desc("JWT signing secret"),
	)

	var envOut strings.Builder
	if err := conf.WriteExample(contract, &envOut); err != nil {
		t.Fatalf("WriteExample returned error: %v", err)
	}
	wantEnv := "# HTTP server port\nPORT=8080\n\n# Primary database connection URL\nDATABASE_URL=\n\n# JWT signing secret\nJWT_SECRET=\n"
	if envOut.String() != wantEnv {
		t.Fatalf("unexpected .env.example:\nwant:\n%s\ngot:\n%s", wantEnv, envOut.String())
	}

	var mdOut strings.Builder
	if err := conf.WriteMarkdown(contract, &mdOut); err != nil {
		t.Fatalf("WriteMarkdown returned error: %v", err)
	}
	for _, fragment := range []string{
		"| Key | Type | Required | Default | Secret | Description |",
		"| PORT | int | no | 8080 | no | HTTP server port |",
		"| DATABASE_URL | string | yes |  | no | Primary database connection URL |",
		"| JWT_SECRET | string | yes |  | yes | JWT signing secret |",
	} {
		if !strings.Contains(mdOut.String(), fragment) {
			t.Fatalf("markdown missing %q:\n%s", fragment, mdOut.String())
		}
	}
}
