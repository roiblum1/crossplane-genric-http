package validator

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/company/provider-generic/internal/config"
	"github.com/pkg/errors"
)

// Validator validates resource parameters against a schema
type Validator struct {
	schema *config.ResourceSchema
}

// NewValidator creates a new validator for a resource schema
func NewValidator(schema *config.ResourceSchema) *Validator {
	return &Validator{
		schema: schema,
	}
}

// ValidationError represents a validation error
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("validation error for field %q: %s", e.Field, e.Message)
}

// ValidationErrors represents multiple validation errors
type ValidationErrors []ValidationError

func (e ValidationErrors) Error() string {
	if len(e) == 0 {
		return "no validation errors"
	}
	var msgs []string
	for _, err := range e {
		msgs = append(msgs, err.Error())
	}
	return strings.Join(msgs, "; ")
}

// Validate validates parameters against the schema
func (v *Validator) Validate(params map[string]interface{}) error {
	var errs ValidationErrors

	// Build a map of field schemas for quick lookup
	fieldSchemas := make(map[string]*config.FieldSchema)
	for i := range v.schema.Fields {
		fieldSchemas[v.schema.Fields[i].Name] = &v.schema.Fields[i]
	}

	// Check required fields
	for _, field := range v.schema.Fields {
		if field.Required {
			if _, exists := params[field.Name]; !exists {
				// Check if there's a default value
				if field.Default == nil {
					errs = append(errs, ValidationError{
						Field:   field.Name,
						Message: "required field is missing",
					})
				}
			}
		}
	}

	// Validate each provided parameter
	for paramName, paramValue := range params {
		fieldSchema, exists := fieldSchemas[paramName]
		if !exists {
			// Unknown field - could be lenient or strict
			// For now, we'll allow unknown fields
			continue
		}

		if err := v.validateField(paramName, paramValue, fieldSchema); err != nil {
			if validationErr, ok := err.(*ValidationError); ok {
				errs = append(errs, *validationErr)
			} else if validationErrs, ok := err.(ValidationErrors); ok {
				errs = append(errs, validationErrs...)
			} else {
				errs = append(errs, ValidationError{
					Field:   paramName,
					Message: err.Error(),
				})
			}
		}
	}

	// Check field dependencies
	for paramName, paramValue := range params {
		fieldSchema, exists := fieldSchemas[paramName]
		if !exists || len(fieldSchema.DependsOn) == 0 {
			continue
		}

		// If this field is set, check that dependencies are also set
		if paramValue != nil {
			for _, dep := range fieldSchema.DependsOn {
				if _, exists := params[dep]; !exists {
					errs = append(errs, ValidationError{
						Field:   paramName,
						Message: fmt.Sprintf("requires field %q to be set", dep),
					})
				}
			}
		}
	}

	if len(errs) > 0 {
		return errs
	}

	return nil
}

// validateField validates a single field
func (v *Validator) validateField(name string, value interface{}, schema *config.FieldSchema) error {
	if value == nil {
		if schema.Required {
			return &ValidationError{Field: name, Message: "cannot be null"}
		}
		return nil
	}

	switch schema.Type {
	case "string":
		return v.validateString(name, value, schema)
	case "number", "integer":
		return v.validateNumber(name, value, schema)
	case "boolean":
		return v.validateBoolean(name, value, schema)
	case "array":
		return v.validateArray(name, value, schema)
	case "object":
		return v.validateObject(name, value, schema)
	default:
		// Unknown type, accept any value
		return nil
	}
}

// validateString validates a string field
func (v *Validator) validateString(name string, value interface{}, schema *config.FieldSchema) error {
	str, ok := value.(string)
	if !ok {
		return &ValidationError{Field: name, Message: fmt.Sprintf("must be a string, got %T", value)}
	}

	// Check enum
	if len(schema.Enum) > 0 {
		found := false
		for _, enumVal := range schema.Enum {
			if enumStr, ok := enumVal.(string); ok && enumStr == str {
				found = true
				break
			}
		}
		if !found {
			return &ValidationError{Field: name, Message: fmt.Sprintf("must be one of %v", schema.Enum)}
		}
	}

	// Check pattern
	if schema.Pattern != "" {
		matched, err := regexp.MatchString(schema.Pattern, str)
		if err != nil {
			return &ValidationError{Field: name, Message: fmt.Sprintf("invalid pattern: %v", err)}
		}
		if !matched {
			return &ValidationError{Field: name, Message: fmt.Sprintf("must match pattern %q", schema.Pattern)}
		}
	}

	// Check length
	if schema.MinLength != nil && len(str) < *schema.MinLength {
		return &ValidationError{Field: name, Message: fmt.Sprintf("must be at least %d characters", *schema.MinLength)}
	}
	if schema.MaxLength != nil && len(str) > *schema.MaxLength {
		return &ValidationError{Field: name, Message: fmt.Sprintf("must be at most %d characters", *schema.MaxLength)}
	}

	return nil
}

// validateNumber validates a number field
func (v *Validator) validateNumber(name string, value interface{}, schema *config.FieldSchema) error {
	var num float64
	switch val := value.(type) {
	case float64:
		num = val
	case float32:
		num = float64(val)
	case int:
		num = float64(val)
	case int32:
		num = float64(val)
	case int64:
		num = float64(val)
	case json.Number:
		f, err := val.Float64()
		if err != nil {
			return &ValidationError{Field: name, Message: fmt.Sprintf("invalid number: %v", err)}
		}
		num = f
	default:
		return &ValidationError{Field: name, Message: fmt.Sprintf("must be a number, got %T", value)}
	}

	// Check integer
	if schema.Type == "integer" && num != float64(int64(num)) {
		return &ValidationError{Field: name, Message: "must be an integer"}
	}

	// Check range
	if schema.Minimum != nil && num < *schema.Minimum {
		return &ValidationError{Field: name, Message: fmt.Sprintf("must be at least %v", *schema.Minimum)}
	}
	if schema.Maximum != nil && num > *schema.Maximum {
		return &ValidationError{Field: name, Message: fmt.Sprintf("must be at most %v", *schema.Maximum)}
	}

	return nil
}

// validateBoolean validates a boolean field
func (v *Validator) validateBoolean(name string, value interface{}, schema *config.FieldSchema) error {
	if _, ok := value.(bool); !ok {
		return &ValidationError{Field: name, Message: fmt.Sprintf("must be a boolean, got %T", value)}
	}
	return nil
}

// validateArray validates an array field
func (v *Validator) validateArray(name string, value interface{}, schema *config.FieldSchema) error {
	arr, ok := value.([]interface{})
	if !ok {
		return &ValidationError{Field: name, Message: fmt.Sprintf("must be an array, got %T", value)}
	}

	// Validate items if schema is provided
	if schema.Items != nil {
		var errs ValidationErrors
		for i, item := range arr {
			itemName := fmt.Sprintf("%s[%d]", name, i)
			if err := v.validateField(itemName, item, schema.Items); err != nil {
				if validationErr, ok := err.(*ValidationError); ok {
					errs = append(errs, *validationErr)
				} else if validationErrs, ok := err.(ValidationErrors); ok {
					errs = append(errs, validationErrs...)
				}
			}
		}
		if len(errs) > 0 {
			return errs
		}
	}

	return nil
}

// validateObject validates an object field
func (v *Validator) validateObject(name string, value interface{}, schema *config.FieldSchema) error {
	obj, ok := value.(map[string]interface{})
	if !ok {
		return &ValidationError{Field: name, Message: fmt.Sprintf("must be an object, got %T", value)}
	}

	// Validate properties if schema is provided
	if len(schema.Properties) > 0 {
		var errs ValidationErrors
		propSchemas := make(map[string]*config.FieldSchema)
		for i := range schema.Properties {
			propSchemas[schema.Properties[i].Name] = &schema.Properties[i]
		}

		for propName, propValue := range obj {
			propSchema, exists := propSchemas[propName]
			if !exists {
				continue // Allow unknown properties
			}

			fullName := fmt.Sprintf("%s.%s", name, propName)
			if err := v.validateField(fullName, propValue, propSchema); err != nil {
				if validationErr, ok := err.(*ValidationError); ok {
					errs = append(errs, *validationErr)
				} else if validationErrs, ok := err.(ValidationErrors); ok {
					errs = append(errs, validationErrs...)
				}
			}
		}

		if len(errs) > 0 {
			return errs
		}
	}

	return nil
}

// ApplyDefaults applies default values to parameters
func (v *Validator) ApplyDefaults(params map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range params {
		result[k] = v
	}

	for _, field := range v.schema.Fields {
		if _, exists := result[field.Name]; !exists && field.Default != nil {
			result[field.Name] = field.Default
		}
	}

	return result
}

// ValidateAndApplyDefaults validates parameters and applies defaults
func (v *Validator) ValidateAndApplyDefaults(params map[string]interface{}) (map[string]interface{}, error) {
	// Apply defaults first
	params = v.ApplyDefaults(params)

	// Then validate
	if err := v.Validate(params); err != nil {
		return nil, errors.Wrap(err, "validation failed")
	}

	return params, nil
}
