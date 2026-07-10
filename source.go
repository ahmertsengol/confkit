package confkit

import (
	"bufio"
	"errors"
	"os"
	"strconv"
	"strings"
)

// Source provides raw string values by configuration key.
type Source interface {
	Lookup(key string) (string, bool)
}

type mapSource map[string]string

// MapSource creates an in-memory source for tests and explicit overrides.
func MapSource(values map[string]string) Source {
	copy := make(map[string]string, len(values))
	for key, value := range values {
		copy[key] = value
	}
	return mapSource(copy)
}

func (s mapSource) Lookup(key string) (string, bool) {
	value, ok := s[key]
	return value, ok
}

type osEnvSource struct{}

func (osEnvSource) Lookup(key string) (string, bool) {
	return os.LookupEnv(key)
}

type dotEnvSource struct {
	values map[string]string
}

func newDotEnvSource(path string) (Source, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	values := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		value = parseDotEnvValue(value)
		if key != "" {
			values[key] = value
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return dotEnvSource{values: values}, nil
}

func (s dotEnvSource) Lookup(key string) (string, bool) {
	value, ok := s.values[key]
	return value, ok
}

type options struct {
	dotEnvPaths []dotEnvFile
	sources     []Source
}

type dotEnvFile struct {
	path     string
	required bool
}

// Option customizes Load.
type Option func(*options)

// WithSource adds an explicit source. Explicit sources have higher precedence
// than .env files and the process environment.
func WithSource(source Source) Option {
	return func(opts *options) {
		if source != nil {
			opts.sources = append(opts.sources, source)
		}
	}
}

// WithDotEnv loads values from a dotenv file when it exists. Missing files are
// ignored so local .env files can be used in development without breaking
// production deployments.
func WithDotEnv(path string) Option {
	return func(opts *options) {
		if path != "" {
			opts.dotEnvPaths = append(opts.dotEnvPaths, dotEnvFile{path: path})
		}
	}
}

// WithRequiredDotEnv loads values from a dotenv file and returns an error when
// the file cannot be read.
func WithRequiredDotEnv(path string) Option {
	return func(opts *options) {
		if path != "" {
			opts.dotEnvPaths = append(opts.dotEnvPaths, dotEnvFile{path: path, required: true})
		}
	}
}

func collectSources(opts options) ([]Source, error) {
	sources := make([]Source, 0, len(opts.dotEnvPaths)+1+len(opts.sources))
	for _, file := range opts.dotEnvPaths {
		source, err := newDotEnvSource(file.path)
		if err != nil {
			if file.required || !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
			continue
		}
		sources = append(sources, source)
	}
	sources = append(sources, osEnvSource{})
	sources = append(sources, opts.sources...)
	return sources, nil
}

func lookup(sources []Source, key string) (string, bool) {
	var value string
	var ok bool
	for _, source := range sources {
		if next, found := source.Lookup(key); found {
			value = next
			ok = true
		}
	}
	return value, ok
}

func parseDotEnvValue(value string) string {
	if value == "" {
		return ""
	}
	if value[0] == '\'' {
		if end := strings.LastIndex(value[1:], "'"); end >= 0 {
			return value[1 : end+1]
		}
		return strings.TrimPrefix(value, "'")
	}
	if value[0] == '"' {
		for i := 1; i < len(value); i++ {
			if value[i] == '"' && value[i-1] != '\\' {
				unquoted, err := strconv.Unquote(value[:i+1])
				if err == nil {
					return unquoted
				}
				return strings.Trim(value[:i+1], `"`)
			}
		}
		return strings.TrimPrefix(value, `"`)
	}
	if index := unquotedCommentIndex(value); index >= 0 {
		value = value[:index]
	}
	return strings.TrimSpace(value)
}

func unquotedCommentIndex(value string) int {
	for i, r := range value {
		if r == '#' && (i == 0 || value[i-1] == ' ' || value[i-1] == '\t') {
			return i
		}
	}
	return -1
}
