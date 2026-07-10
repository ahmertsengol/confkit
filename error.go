package confkit

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	CodeRequired         = "required"
	CodeInvalidType      = "invalid_type"
	CodeMin              = "min"
	CodeMax              = "max"
	CodeRegex            = "regex"
	CodeInvalidURL       = "invalid_url"
	CodeInvalidEnum      = "invalid_enum"
	CodeInvalidEmail     = "invalid_email"
	CodeInvalidHost      = "invalid_hostname"
	CodeInvalidIP        = "invalid_ip"
	CodeNonEmpty         = "non_empty"
	CodeInvalidRegex     = "invalid_regex"
	CodeInvalidContract  = "invalid_contract"
	CodeCustomValidation = "custom_validation"
	CodeDuplicateKey     = "duplicate_key"
	CodeUnconfigured     = "unconfigured_field"
	CodeUnknown          = "unknown_field"
)

// Issue describes one configuration problem.
type Issue struct {
	Key     string
	Code    string
	Message string
	Secret  bool
}

// Error aggregates all configuration issues found in a load attempt.
type Error struct {
	Issues []Issue
}

func (e *Error) Error() string {
	if e == nil || len(e.Issues) == 0 {
		return "Invalid configuration."
	}
	var b strings.Builder
	b.WriteString("Invalid configuration:")
	for _, issue := range e.Issues {
		b.WriteString("\n\n")
		b.WriteString(issue.Key)
		b.WriteString("\n  ")
		b.WriteString(issue.Message)
	}
	return b.String()
}

func issue(spec *fieldSpec, code, message string) *Issue {
	return &Issue{
		Key:     spec.key,
		Code:    code,
		Message: message,
		Secret:  spec.secret,
	}
}

func displayString(value string, secret bool) string {
	if secret {
		return "[REDACTED]"
	}
	return strconv.Quote(value)
}

func displayAny(value any, secret bool) string {
	if secret {
		return "[REDACTED]"
	}
	switch typed := value.(type) {
	case float64:
		return strconv.Quote(formatFloat(typed))
	default:
		return strconv.Quote(fmt.Sprint(value))
	}
}

func formatFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}
