package confkit

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Load reads configuration values from sources, validates them with the
// contract, and assigns the typed result into T.
func Load[T any](contract *ConfigContract, opts ...Option) (T, error) {
	var zero T
	if contract == nil {
		contract = Contract()
	}
	if issues := contract.validate(); len(issues) > 0 {
		return zero, &Error{Issues: issues}
	}

	var cfg options
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	sources, err := collectSources(cfg)
	if err != nil {
		return zero, err
	}

	result := zero
	value := reflect.ValueOf(&result).Elem()
	fields, mappingIssues, err := structFields(value)
	if err != nil {
		return zero, err
	}

	issues := append([]Issue(nil), mappingIssues...)
	if contract.strict {
		issues = append(issues, unconfiguredFieldIssues(contract, fields)...)
	}
	for _, spec := range contract.fields {
		target, ok := fields[spec.key]
		if !ok {
			issues = append(issues, Issue{
				Key:     spec.key,
				Code:    CodeUnknown,
				Message: "Contract key does not match any exported struct field.",
				Secret:  spec.secret,
			})
			continue
		}

		parsed, parseIssues := resolveField(spec, sources)
		if len(parseIssues) > 0 {
			issues = append(issues, parseIssues...)
			continue
		}
		if parsed == nil {
			continue
		}
		if !assignable(parsed, target.Type()) {
			issues = append(issues, Issue{
				Key:     spec.key,
				Code:    CodeInvalidType,
				Message: fmt.Sprintf("Parsed value type %T cannot be assigned to struct field type %s.", parsed, target.Type()),
				Secret:  spec.secret,
			})
			continue
		}
		assignValue(target, parsed)
	}

	if len(issues) > 0 {
		return zero, &Error{Issues: issues}
	}
	return result, nil
}

func unconfiguredFieldIssues(contract *ConfigContract, fields map[string]reflect.Value) []Issue {
	configured := map[string]struct{}{}
	for _, spec := range contract.fields {
		configured[spec.key] = struct{}{}
	}
	var issues []Issue
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if _, ok := configured[key]; ok {
			continue
		}
		issues = append(issues, Issue{
			Key:     key,
			Code:    CodeUnconfigured,
			Message: "Struct field is not represented in the configuration contract.",
		})
	}
	return issues
}

func (c *ConfigContract) validate() []Issue {
	if c == nil {
		return nil
	}
	var issues []Issue
	seen := map[string]struct{}{}
	for _, spec := range c.fields {
		if spec == nil {
			continue
		}
		if strings.TrimSpace(spec.key) == "" {
			issues = append(issues, Issue{
				Key:     spec.key,
				Code:    CodeInvalidContract,
				Message: "Configuration key must not be empty.",
				Secret:  spec.secret,
			})
			continue
		}
		if _, ok := seen[spec.key]; ok {
			issues = append(issues, Issue{
				Key:     spec.key,
				Code:    CodeDuplicateKey,
				Message: "Configuration key is defined more than once in the contract.",
				Secret:  spec.secret,
			})
			continue
		}
		seen[spec.key] = struct{}{}
		issues = append(issues, spec.contractIssues...)
	}
	return issues
}

func (c *ConfigContract) validateDefaults() []Issue {
	if c == nil {
		return nil
	}
	var issues []Issue
	for _, spec := range c.fields {
		if spec == nil || !spec.hasDefault {
			continue
		}
		_, validationIssues := validateValue(spec.defaultValue, spec)
		issues = append(issues, validationIssues...)
		issues = append(issues, validateListDefault(spec)...)
	}
	return issues
}

func validateListDefault(spec *fieldSpec) []Issue {
	if spec.typeName != "list" {
		return nil
	}
	list, ok := spec.defaultValue.([]string)
	if !ok {
		return []Issue{{
			Key:     spec.key,
			Code:    CodeInvalidContract,
			Message: "List default value must be []string.",
			Secret:  spec.secret,
		}}
	}
	var issues []Issue
	for _, item := range list {
		if strings.Contains(item, spec.listSeparator) {
			issues = append(issues, Issue{
				Key:     spec.key,
				Code:    CodeInvalidContract,
				Message: fmt.Sprintf("List default item %q contains separator %q and cannot round-trip through .env.example.", item, spec.listSeparator),
				Secret:  spec.secret,
			})
		}
	}
	return issues
}

// LoadEnv loads a struct directly from the process environment using conf tags
// and field types. Missing values leave the field's zero value unchanged.
func LoadEnv[T any]() (T, error) {
	var zero T
	result := zero
	value := reflect.ValueOf(&result).Elem()
	fields, mappingIssues, err := structFields(value)
	if err != nil {
		return zero, err
	}

	issues := append([]Issue(nil), mappingIssues...)
	for key, target := range fields {
		raw, ok := osEnvSource{}.Lookup(key)
		if !ok {
			continue
		}
		spec := inferredSpec(key, target.Type())
		if spec == nil {
			issues = append(issues, Issue{
				Key:     key,
				Code:    CodeInvalidType,
				Message: fmt.Sprintf("Unsupported struct field type %s.", target.Type()),
			})
			continue
		}
		parsed, parseIssue := spec.parse(raw, spec)
		if parseIssue != nil {
			issues = append(issues, *parseIssue)
			continue
		}
		assignValue(target, parsed)
	}
	if len(issues) > 0 {
		return zero, &Error{Issues: issues}
	}
	return result, nil
}

func resolveField(spec *fieldSpec, sources []Source) (any, []Issue) {
	raw, found := lookup(sources, spec.key)
	if !found {
		if spec.hasDefault {
			return validateValue(spec.defaultValue, spec)
		}
		if spec.required {
			return nil, []Issue{*issue(spec, CodeRequired, "Required environment variable is missing.")}
		}
		return nil, nil
	}
	if raw == "" && spec.required && !spec.hasDefault {
		return nil, []Issue{*issue(spec, CodeRequired, "Required environment variable is missing.")}
	}
	parsed, parseIssue := spec.parse(raw, spec)
	if parseIssue != nil {
		return nil, []Issue{*parseIssue}
	}
	return validateValue(parsed, spec)
}

func validateValue(value any, spec *fieldSpec) (any, []Issue) {
	var issues []Issue
	for _, validate := range spec.validators {
		if validationIssue := validate(value, spec); validationIssue != nil {
			issues = append(issues, *validationIssue)
		}
	}
	if len(issues) > 0 {
		return nil, issues
	}
	return value, nil
}

func structFields(value reflect.Value) (map[string]reflect.Value, []Issue, error) {
	if value.Kind() != reflect.Struct {
		return nil, nil, fmt.Errorf("confkit: Load target must be a struct, got %s", value.Kind())
	}
	fields := map[string]reflect.Value{}
	var issues []Issue
	valueType := value.Type()
	for i := 0; i < value.NumField(); i++ {
		structField := valueType.Field(i)
		if structField.PkgPath != "" {
			continue
		}
		tag := structField.Tag.Get("conf")
		if tag == "-" {
			continue
		}
		key := strings.TrimSpace(strings.Split(tag, ",")[0])
		if key == "" {
			key = screamingSnake(structField.Name)
		}
		if _, exists := fields[key]; exists {
			issues = append(issues, Issue{
				Key:     key,
				Code:    CodeDuplicateKey,
				Message: "Struct fields map to the same configuration key.",
			})
			continue
		}
		fields[key] = value.Field(i)
	}
	return fields, issues, nil
}

func inferredSpec(key string, target reflect.Type) *fieldSpec {
	switch target {
	case reflect.TypeOf(""):
		return String(key).fieldSpec
	case reflect.TypeOf(0):
		return Int(key).fieldSpec
	case reflect.TypeOf(float64(0)):
		return Float(key).fieldSpec
	case reflect.TypeOf(false):
		return Bool(key).fieldSpec
	case reflect.TypeOf(time.Duration(0)):
		return Duration(key).fieldSpec
	}
	if target.Kind() == reflect.Slice && target.Elem().Kind() == reflect.String {
		return List(key).fieldSpec
	}
	return nil
}

func assignValue(target reflect.Value, value any) {
	source := reflect.ValueOf(value)
	if source.Type().AssignableTo(target.Type()) {
		target.Set(source)
		return
	}
	target.Set(source.Convert(target.Type()))
}

func screamingSnake(input string) string {
	if input == "" {
		return ""
	}
	var words []string
	var current []rune
	runes := []rune(input)
	for i, r := range runes {
		if i > 0 && unicode.IsUpper(r) {
			prev := runes[i-1]
			var next rune
			if i+1 < len(runes) {
				next = runes[i+1]
			}
			if unicode.IsLower(prev) || (next != 0 && unicode.IsLower(next)) {
				words = append(words, string(current))
				current = nil
			}
		}
		current = append(current, unicode.ToUpper(r))
	}
	if len(current) > 0 {
		words = append(words, string(current))
	}
	return strings.Join(words, "_")
}

func defaultString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case int:
		return strconv.Itoa(typed)
	case float64:
		return formatFloat(typed)
	case bool:
		return strconv.FormatBool(typed)
	case time.Duration:
		return typed.String()
	case []string:
		return strings.Join(typed, ",")
	default:
		return fmt.Sprint(value)
	}
}
