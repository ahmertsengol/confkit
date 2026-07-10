package confkit

import (
	"fmt"
	"net"
	"net/mail"
	"reflect"
	"regexp"
	"strings"
	"time"
)

// ConfigContract describes the configuration keys, parsers, validation rules,
// and documentation metadata used by Load.
type ConfigContract struct {
	fields []*fieldSpec
	strict bool
}

// Contract creates a configuration contract from field builders.
func Contract(fields ...Field) *ConfigContract {
	specs := make([]*fieldSpec, 0, len(fields))
	for _, field := range fields {
		if field == nil {
			continue
		}
		specs = append(specs, field.spec())
	}
	return &ConfigContract{fields: specs}
}

// Strict rejects exported struct fields that are not represented in the
// contract. It is useful for service configuration where zero-value drift should
// be treated as a startup error.
func (c *ConfigContract) Strict() *ConfigContract {
	if c != nil {
		c.strict = true
	}
	return c
}

// Field is implemented by all configuration field builders.
type Field interface {
	spec() *fieldSpec
}

type validator func(value any, spec *fieldSpec) *Issue

type fieldSpec struct {
	key            string
	typeName       string
	required       bool
	hasDefault     bool
	defaultValue   any
	secret         bool
	description    string
	parse          func(raw string, spec *fieldSpec) (any, *Issue)
	formatDefault  func(value any) string
	validators     []validator
	contractIssues []Issue
	listSeparator  string
}

func (f *fieldSpec) spec() *fieldSpec {
	return f
}

func (f *fieldSpec) Required() *fieldSpec {
	f.required = true
	return f
}

func (f *fieldSpec) Optional() *fieldSpec {
	f.required = false
	return f
}

func (f *fieldSpec) Secret() *fieldSpec {
	f.secret = true
	return f
}

func (f *fieldSpec) Desc(description string) *fieldSpec {
	f.description = description
	return f
}

func (f *fieldSpec) Description(description string) *fieldSpec {
	return f.Desc(description)
}

// StringField validates string configuration values.
type StringField struct {
	*fieldSpec
}

// String creates a string field.
func String(key string) *StringField {
	return &StringField{fieldSpec: &fieldSpec{
		key:      key,
		typeName: "string",
		parse: func(raw string, _ *fieldSpec) (any, *Issue) {
			return raw, nil
		},
	}}
}

func (f *StringField) Required() *StringField {
	f.fieldSpec.Required()
	return f
}

func (f *StringField) Optional() *StringField {
	f.fieldSpec.Optional()
	return f
}

func (f *StringField) Default(value string) *StringField {
	f.hasDefault = true
	f.defaultValue = value
	return f
}

func (f *StringField) Secret() *StringField {
	f.fieldSpec.Secret()
	return f
}

func (f *StringField) Desc(description string) *StringField {
	f.fieldSpec.Desc(description)
	return f
}

func (f *StringField) Description(description string) *StringField {
	return f.Desc(description)
}

func (f *StringField) Min(min int) *StringField {
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		str := value.(string)
		if len(str) >= min {
			return nil
		}
		return issue(spec, CodeMin, fmt.Sprintf("Must be at least %d characters. Current value: %s.", min, displayString(str, spec.secret)))
	})
	return f
}

func (f *StringField) Max(max int) *StringField {
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		str := value.(string)
		if len(str) <= max {
			return nil
		}
		return issue(spec, CodeMax, fmt.Sprintf("Must be at most %d characters. Current value: %s.", max, displayString(str, spec.secret)))
	})
	return f
}

func (f *StringField) Regex(pattern string) *StringField {
	re, err := regexp.Compile(pattern)
	if err != nil {
		f.contractIssues = append(f.contractIssues, Issue{
			Key:     f.key,
			Code:    CodeInvalidRegex,
			Message: fmt.Sprintf("Invalid regex pattern %q: %s.", pattern, err),
			Secret:  f.secret,
		})
		return f
	}
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		str := value.(string)
		if re.MatchString(str) {
			return nil
		}
		return issue(spec, CodeRegex, fmt.Sprintf("Must match pattern %q, got %s.", pattern, displayString(str, spec.secret)))
	})
	return f
}

func (f *StringField) URL() *StringField {
	f.validators = append(f.validators, validateURL)
	return f
}

func (f *StringField) Email() *StringField {
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		str := value.(string)
		address, err := mail.ParseAddress(str)
		if err == nil && address.Address == str {
			return nil
		}
		return issue(spec, CodeInvalidEmail, fmt.Sprintf("Expected email address, got %s.", displayString(str, spec.secret)))
	})
	return f
}

func (f *StringField) Hostname() *StringField {
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		str := value.(string)
		if validHostname(str) {
			return nil
		}
		return issue(spec, CodeInvalidHost, fmt.Sprintf("Expected hostname, got %s.", displayString(str, spec.secret)))
	})
	return f
}

func (f *StringField) IP() *StringField {
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		str := value.(string)
		if net.ParseIP(str) != nil {
			return nil
		}
		return issue(spec, CodeInvalidIP, fmt.Sprintf("Expected IP address, got %s.", displayString(str, spec.secret)))
	})
	return f
}

func (f *StringField) NonEmpty() *StringField {
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		str := value.(string)
		if strings.TrimSpace(str) != "" {
			return nil
		}
		return issue(spec, CodeNonEmpty, "Must not be empty.")
	})
	return f
}

func (f *StringField) Validate(code, message string, fn func(string) bool) *StringField {
	code, message = normalizeCustomValidation(code, message)
	if fn == nil {
		f.contractIssues = append(f.contractIssues, Issue{
			Key:     f.key,
			Code:    CodeInvalidContract,
			Message: "Custom string validator must not be nil.",
			Secret:  f.secret,
		})
		return f
	}
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		str := value.(string)
		if fn(str) {
			return nil
		}
		return issue(spec, code, message)
	})
	return f
}

// IntField validates integer configuration values.
type IntField struct {
	*fieldSpec
}

// Int creates an integer field.
func Int(key string) *IntField {
	return &IntField{fieldSpec: &fieldSpec{
		key:      key,
		typeName: "int",
		parse:    parseInt,
	}}
}

func (f *IntField) Required() *IntField {
	f.fieldSpec.Required()
	return f
}

func (f *IntField) Optional() *IntField {
	f.fieldSpec.Optional()
	return f
}

func (f *IntField) Default(value int) *IntField {
	f.hasDefault = true
	f.defaultValue = value
	return f
}

func (f *IntField) Secret() *IntField {
	f.fieldSpec.Secret()
	return f
}

func (f *IntField) Desc(description string) *IntField {
	f.fieldSpec.Desc(description)
	return f
}

func (f *IntField) Description(description string) *IntField {
	return f.Desc(description)
}

func (f *IntField) Min(min int) *IntField {
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		number := value.(int)
		if number >= min {
			return nil
		}
		return issue(spec, CodeMin, fmt.Sprintf("Must be at least %d, got %s.", min, displayAny(number, spec.secret)))
	})
	return f
}

func (f *IntField) Max(max int) *IntField {
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		number := value.(int)
		if number <= max {
			return nil
		}
		return issue(spec, CodeMax, fmt.Sprintf("Must be at most %d, got %s.", max, displayAny(number, spec.secret)))
	})
	return f
}

func (f *IntField) Validate(code, message string, fn func(int) bool) *IntField {
	code, message = normalizeCustomValidation(code, message)
	if fn == nil {
		f.contractIssues = append(f.contractIssues, Issue{
			Key:     f.key,
			Code:    CodeInvalidContract,
			Message: "Custom int validator must not be nil.",
			Secret:  f.secret,
		})
		return f
	}
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		number := value.(int)
		if fn(number) {
			return nil
		}
		return issue(spec, code, message)
	})
	return f
}

// FloatField validates float64 configuration values.
type FloatField struct {
	*fieldSpec
}

// Float creates a float64 field.
func Float(key string) *FloatField {
	return &FloatField{fieldSpec: &fieldSpec{
		key:      key,
		typeName: "float",
		parse:    parseFloat,
	}}
}

func (f *FloatField) Required() *FloatField {
	f.fieldSpec.Required()
	return f
}

func (f *FloatField) Optional() *FloatField {
	f.fieldSpec.Optional()
	return f
}

func (f *FloatField) Default(value float64) *FloatField {
	f.hasDefault = true
	f.defaultValue = value
	return f
}

func (f *FloatField) Secret() *FloatField {
	f.fieldSpec.Secret()
	return f
}

func (f *FloatField) Desc(description string) *FloatField {
	f.fieldSpec.Desc(description)
	return f
}

func (f *FloatField) Description(description string) *FloatField {
	return f.Desc(description)
}

func (f *FloatField) Min(min float64) *FloatField {
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		number := value.(float64)
		if number >= min {
			return nil
		}
		return issue(spec, CodeMin, fmt.Sprintf("Must be at least %s, got %s.", formatFloat(min), displayAny(number, spec.secret)))
	})
	return f
}

func (f *FloatField) Max(max float64) *FloatField {
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		number := value.(float64)
		if number <= max {
			return nil
		}
		return issue(spec, CodeMax, fmt.Sprintf("Must be at most %s, got %s.", formatFloat(max), displayAny(number, spec.secret)))
	})
	return f
}

func (f *FloatField) Validate(code, message string, fn func(float64) bool) *FloatField {
	code, message = normalizeCustomValidation(code, message)
	if fn == nil {
		f.contractIssues = append(f.contractIssues, Issue{
			Key:     f.key,
			Code:    CodeInvalidContract,
			Message: "Custom float validator must not be nil.",
			Secret:  f.secret,
		})
		return f
	}
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		number := value.(float64)
		if fn(number) {
			return nil
		}
		return issue(spec, code, message)
	})
	return f
}

// BoolField validates boolean configuration values.
type BoolField struct {
	*fieldSpec
}

// Bool creates a boolean field.
func Bool(key string) *BoolField {
	return &BoolField{fieldSpec: &fieldSpec{
		key:      key,
		typeName: "bool",
		parse:    parseBool,
	}}
}

func (f *BoolField) Required() *BoolField {
	f.fieldSpec.Required()
	return f
}

func (f *BoolField) Optional() *BoolField {
	f.fieldSpec.Optional()
	return f
}

func (f *BoolField) Default(value bool) *BoolField {
	f.hasDefault = true
	f.defaultValue = value
	return f
}

func (f *BoolField) Secret() *BoolField {
	f.fieldSpec.Secret()
	return f
}

func (f *BoolField) Desc(description string) *BoolField {
	f.fieldSpec.Desc(description)
	return f
}

func (f *BoolField) Description(description string) *BoolField {
	return f.Desc(description)
}

func (f *BoolField) Validate(code, message string, fn func(bool) bool) *BoolField {
	code, message = normalizeCustomValidation(code, message)
	if fn == nil {
		f.contractIssues = append(f.contractIssues, Issue{
			Key:     f.key,
			Code:    CodeInvalidContract,
			Message: "Custom bool validator must not be nil.",
			Secret:  f.secret,
		})
		return f
	}
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		boolean := value.(bool)
		if fn(boolean) {
			return nil
		}
		return issue(spec, code, message)
	})
	return f
}

// DurationField validates time.Duration configuration values.
type DurationField struct {
	*fieldSpec
}

// Duration creates a time.Duration field parsed with time.ParseDuration.
func Duration(key string) *DurationField {
	return &DurationField{fieldSpec: &fieldSpec{
		key:      key,
		typeName: "duration",
		parse:    parseDuration,
	}}
}

func (f *DurationField) Required() *DurationField {
	f.fieldSpec.Required()
	return f
}

func (f *DurationField) Optional() *DurationField {
	f.fieldSpec.Optional()
	return f
}

func (f *DurationField) Default(value time.Duration) *DurationField {
	f.hasDefault = true
	f.defaultValue = value
	return f
}

func (f *DurationField) Secret() *DurationField {
	f.fieldSpec.Secret()
	return f
}

func (f *DurationField) Desc(description string) *DurationField {
	f.fieldSpec.Desc(description)
	return f
}

func (f *DurationField) Description(description string) *DurationField {
	return f.Desc(description)
}

func (f *DurationField) Min(min time.Duration) *DurationField {
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		duration := value.(time.Duration)
		if duration >= min {
			return nil
		}
		return issue(spec, CodeMin, fmt.Sprintf("Must be at least %s, got %s.", min, displayAny(duration, spec.secret)))
	})
	return f
}

func (f *DurationField) Max(max time.Duration) *DurationField {
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		duration := value.(time.Duration)
		if duration <= max {
			return nil
		}
		return issue(spec, CodeMax, fmt.Sprintf("Must be at most %s, got %s.", max, displayAny(duration, spec.secret)))
	})
	return f
}

func (f *DurationField) Validate(code, message string, fn func(time.Duration) bool) *DurationField {
	code, message = normalizeCustomValidation(code, message)
	if fn == nil {
		f.contractIssues = append(f.contractIssues, Issue{
			Key:     f.key,
			Code:    CodeInvalidContract,
			Message: "Custom duration validator must not be nil.",
			Secret:  f.secret,
		})
		return f
	}
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		duration := value.(time.Duration)
		if fn(duration) {
			return nil
		}
		return issue(spec, code, message)
	})
	return f
}

// EnumField validates a string against a fixed set of values.
type EnumField struct {
	*fieldSpec
	allowed []string
}

// Enum creates an enum field.
func Enum(key string, values ...string) *EnumField {
	field := &EnumField{
		fieldSpec: &fieldSpec{
			key:      key,
			typeName: "enum",
			parse: func(raw string, _ *fieldSpec) (any, *Issue) {
				return raw, nil
			},
		},
		allowed: append([]string(nil), values...),
	}
	field.validators = append(field.validators, func(value any, spec *fieldSpec) *Issue {
		str := value.(string)
		for _, allowed := range field.allowed {
			if str == allowed {
				return nil
			}
		}
		return issue(spec, CodeInvalidEnum, fmt.Sprintf("Expected one of %s, got %s.", strings.Join(field.allowed, ", "), displayString(str, spec.secret)))
	})
	return field
}

func (f *EnumField) Required() *EnumField {
	f.fieldSpec.Required()
	return f
}

func (f *EnumField) Optional() *EnumField {
	f.fieldSpec.Optional()
	return f
}

func (f *EnumField) Default(value string) *EnumField {
	f.hasDefault = true
	f.defaultValue = value
	return f
}

func (f *EnumField) Secret() *EnumField {
	f.fieldSpec.Secret()
	return f
}

func (f *EnumField) Desc(description string) *EnumField {
	f.fieldSpec.Desc(description)
	return f
}

func (f *EnumField) Description(description string) *EnumField {
	return f.Desc(description)
}

func (f *EnumField) Validate(code, message string, fn func(string) bool) *EnumField {
	code, message = normalizeCustomValidation(code, message)
	if fn == nil {
		f.contractIssues = append(f.contractIssues, Issue{
			Key:     f.key,
			Code:    CodeInvalidContract,
			Message: "Custom enum validator must not be nil.",
			Secret:  f.secret,
		})
		return f
	}
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		str := value.(string)
		if fn(str) {
			return nil
		}
		return issue(spec, code, message)
	})
	return f
}

// ListField validates comma-separated string lists.
type ListField struct {
	*fieldSpec
	separator string
}

// List creates a comma-separated string list field.
func List(key string) *ListField {
	field := &ListField{
		fieldSpec: &fieldSpec{
			key:           key,
			typeName:      "list",
			listSeparator: ",",
		},
		separator: ",",
	}
	field.parse = func(raw string, _ *fieldSpec) (any, *Issue) {
		if raw == "" {
			return []string{}, nil
		}
		parts := strings.Split(raw, field.separator)
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			out = append(out, strings.TrimSpace(part))
		}
		return out, nil
	}
	field.formatDefault = func(value any) string {
		list, ok := value.([]string)
		if !ok {
			return defaultString(value)
		}
		return strings.Join(list, field.separator)
	}
	return field
}

func (f *ListField) Required() *ListField {
	f.fieldSpec.Required()
	return f
}

func (f *ListField) Optional() *ListField {
	f.fieldSpec.Optional()
	return f
}

func (f *ListField) Default(value []string) *ListField {
	f.hasDefault = true
	f.defaultValue = append([]string(nil), value...)
	return f
}

func (f *ListField) Secret() *ListField {
	f.fieldSpec.Secret()
	return f
}

func (f *ListField) Desc(description string) *ListField {
	f.fieldSpec.Desc(description)
	return f
}

func (f *ListField) Description(description string) *ListField {
	return f.Desc(description)
}

func (f *ListField) Separator(separator string) *ListField {
	if separator != "" {
		f.separator = separator
		f.listSeparator = separator
	}
	return f
}

func (f *ListField) Min(min int) *ListField {
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		list := value.([]string)
		if len(list) >= min {
			return nil
		}
		return issue(spec, CodeMin, fmt.Sprintf("Must contain at least %d values, got %d.", min, len(list)))
	})
	return f
}

func (f *ListField) Max(max int) *ListField {
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		list := value.([]string)
		if len(list) <= max {
			return nil
		}
		return issue(spec, CodeMax, fmt.Sprintf("Must contain at most %d values, got %d.", max, len(list)))
	})
	return f
}

func (f *ListField) Validate(code, message string, fn func([]string) bool) *ListField {
	code, message = normalizeCustomValidation(code, message)
	if fn == nil {
		f.contractIssues = append(f.contractIssues, Issue{
			Key:     f.key,
			Code:    CodeInvalidContract,
			Message: "Custom list validator must not be nil.",
			Secret:  f.secret,
		})
		return f
	}
	f.validators = append(f.validators, func(value any, spec *fieldSpec) *Issue {
		list := value.([]string)
		if fn(list) {
			return nil
		}
		return issue(spec, code, message)
	})
	return f
}

func assignable(value any, target reflect.Type) bool {
	if value == nil {
		return false
	}
	valueType := reflect.TypeOf(value)
	return valueType.AssignableTo(target) || valueType.ConvertibleTo(target)
}

func validHostname(hostname string) bool {
	if len(hostname) == 0 || len(hostname) > 253 {
		return false
	}
	hostname = strings.TrimSuffix(hostname, ".")
	for _, label := range strings.Split(hostname, ".") {
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' {
				continue
			}
			return false
		}
	}
	return true
}

func normalizeCustomValidation(code, message string) (string, string) {
	if strings.TrimSpace(code) == "" {
		code = CodeCustomValidation
	}
	if strings.TrimSpace(message) == "" {
		message = "Custom validation failed."
	}
	return code, message
}
