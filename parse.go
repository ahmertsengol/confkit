package confkit

import (
	"fmt"
	"net/url"
	"strconv"
	"time"
)

func parseInt(raw string, spec *fieldSpec) (any, *Issue) {
	value, err := strconv.Atoi(raw)
	if err != nil {
		return nil, issue(spec, CodeInvalidType, fmt.Sprintf("Expected integer, got %s.", displayString(raw, spec.secret)))
	}
	return value, nil
}

func parseFloat(raw string, spec *fieldSpec) (any, *Issue) {
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return nil, issue(spec, CodeInvalidType, fmt.Sprintf("Expected float, got %s.", displayString(raw, spec.secret)))
	}
	return value, nil
}

func parseBool(raw string, spec *fieldSpec) (any, *Issue) {
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return nil, issue(spec, CodeInvalidType, fmt.Sprintf("Expected boolean, got %s.", displayString(raw, spec.secret)))
	}
	return value, nil
}

func parseDuration(raw string, spec *fieldSpec) (any, *Issue) {
	value, err := time.ParseDuration(raw)
	if err != nil {
		return nil, issue(spec, CodeInvalidType, fmt.Sprintf("Expected duration, got %s.", displayString(raw, spec.secret)))
	}
	return value, nil
}

func validateURL(value any, spec *fieldSpec) *Issue {
	str := value.(string)
	parsed, err := url.ParseRequestURI(str)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return issue(spec, CodeInvalidURL, fmt.Sprintf("Expected URL, got %s.", displayString(str, spec.secret)))
	}
	return nil
}
