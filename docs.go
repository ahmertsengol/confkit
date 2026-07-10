package confkit

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// WriteExample writes a deterministic .env.example from contract metadata.
func WriteExample(contract *ConfigContract, writer io.Writer) error {
	if contract == nil {
		contract = Contract()
	}
	if issues := contract.validate(); len(issues) > 0 {
		return &Error{Issues: issues}
	}
	if issues := contract.validateDefaults(); len(issues) > 0 {
		return &Error{Issues: issues}
	}
	for i, spec := range contract.fields {
		if i > 0 {
			if _, err := fmt.Fprintln(writer); err != nil {
				return err
			}
		}
		if spec.description != "" {
			if _, err := fmt.Fprintf(writer, "# %s\n", spec.description); err != nil {
				return err
			}
		}
		value := ""
		if spec.hasDefault && !spec.secret {
			value = dotEnvValue(defaultStringForSpec(spec))
		}
		if _, err := fmt.Fprintf(writer, "%s=%s\n", spec.key, value); err != nil {
			return err
		}
	}
	return nil
}

// WriteMarkdown writes a Markdown table documenting the contract.
func WriteMarkdown(contract *ConfigContract, writer io.Writer) error {
	if contract == nil {
		contract = Contract()
	}
	if issues := contract.validate(); len(issues) > 0 {
		return &Error{Issues: issues}
	}
	if issues := contract.validateDefaults(); len(issues) > 0 {
		return &Error{Issues: issues}
	}
	if _, err := fmt.Fprintln(writer, "| Key | Type | Required | Default | Secret | Description |"); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(writer, "|---|---|---|---|---|---|"); err != nil {
		return err
	}
	for _, spec := range contract.fields {
		required := "no"
		if spec.required && !spec.hasDefault {
			required = "yes"
		}
		secret := "no"
		if spec.secret {
			secret = "yes"
		}
		defaultValue := ""
		if spec.hasDefault && !spec.secret {
			defaultValue = defaultStringForSpec(spec)
		}
		if _, err := fmt.Fprintf(
			writer,
			"| %s | %s | %s | %s | %s | %s |\n",
			escapeMarkdownCell(spec.key),
			escapeMarkdownCell(spec.typeName),
			required,
			escapeMarkdownCell(defaultValue),
			secret,
			escapeMarkdownCell(spec.description),
		); err != nil {
			return err
		}
	}
	return nil
}

func escapeMarkdownCell(value string) string {
	normalized := strings.Join(strings.Fields(value), " ")
	return strings.ReplaceAll(normalized, "|", "\\|")
}

func defaultStringForSpec(spec *fieldSpec) string {
	if spec.formatDefault != nil {
		return spec.formatDefault(spec.defaultValue)
	}
	return defaultString(spec.defaultValue)
}

func dotEnvValue(value string) string {
	if value == "" {
		return ""
	}
	if !needsDotEnvQuoting(value) {
		return value
	}
	return strconv.Quote(value)
}

func needsDotEnvQuoting(value string) bool {
	for i, r := range value {
		if r == '\n' || r == '\r' || r == '"' || r == '\'' {
			return true
		}
		if r == '#' && (i == 0 || value[i-1] == ' ' || value[i-1] == '\t') {
			return true
		}
		if r == ' ' || r == '\t' {
			return true
		}
	}
	return false
}
