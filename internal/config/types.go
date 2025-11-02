package config

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"

	"github.com/pkg/errors"
	"sigs.k8s.io/yaml"
)

// ResourceConfig defines the configuration for all resource types
type ResourceConfig struct {
	APIBaseURL string                    `json:"apiBaseURL" yaml:"apiBaseURL"`
	Resources  map[string]ResourceSchema `json:"resources" yaml:"resources"`
	mu         sync.RWMutex
}

// ResourceSchema defines the schema for a specific resource type
type ResourceSchema struct {
	// Name is the resource type name (e.g., MongoDB, S3)
	Name string `json:"name" yaml:"name"`

	// Endpoint is the API endpoint for this resource (e.g., /api/mongodb)
	Endpoint string `json:"endpoint" yaml:"endpoint"`

	// Method is the HTTP method for creation (default: POST)
	Method string `json:"method,omitempty" yaml:"method,omitempty"`

	// IDField specifies which field in the response contains the resource ID
	IDField string `json:"idField" yaml:"idField"`

	// StatusField specifies which field in the response contains the status
	StatusField string `json:"statusField,omitempty" yaml:"statusField,omitempty"`

	// Fields defines the schema for this resource type
	Fields []FieldSchema `json:"fields" yaml:"fields"`

	// GetEndpoint is the endpoint pattern for getting a resource (e.g., /api/mongodb/{id})
	GetEndpoint string `json:"getEndpoint,omitempty" yaml:"getEndpoint,omitempty"`

	// UpdateEndpoint is the endpoint pattern for updating a resource
	UpdateEndpoint string `json:"updateEndpoint,omitempty" yaml:"updateEndpoint,omitempty"`

	// DeleteEndpoint is the endpoint pattern for deleting a resource
	DeleteEndpoint string `json:"deleteEndpoint,omitempty" yaml:"deleteEndpoint,omitempty"`

	// Transformations define field transformations
	Transformations []Transformation `json:"transformations,omitempty" yaml:"transformations,omitempty"`
}

// FieldSchema defines the schema for a field
type FieldSchema struct {
	// Name is the field name
	Name string `json:"name" yaml:"name"`

	// Type is the field type (string, number, integer, boolean, object, array)
	Type string `json:"type" yaml:"type"`

	// Required indicates if the field is required
	Required bool `json:"required,omitempty" yaml:"required,omitempty"`

	// Default is the default value if not provided
	Default interface{} `json:"default,omitempty" yaml:"default,omitempty"`

	// Enum defines allowed values
	Enum []interface{} `json:"enum,omitempty" yaml:"enum,omitempty"`

	// Pattern is a regex pattern for string validation
	Pattern string `json:"pattern,omitempty" yaml:"pattern,omitempty"`

	// MinLength is the minimum length for strings
	MinLength *int `json:"minLength,omitempty" yaml:"minLength,omitempty"`

	// MaxLength is the maximum length for strings
	MaxLength *int `json:"maxLength,omitempty" yaml:"maxLength,omitempty"`

	// Minimum is the minimum value for numbers
	Minimum *float64 `json:"minimum,omitempty" yaml:"minimum,omitempty"`

	// Maximum is the maximum value for numbers
	Maximum *float64 `json:"maximum,omitempty" yaml:"maximum,omitempty"`

	// DependsOn specifies fields that must be set if this field is set
	DependsOn []string `json:"dependsOn,omitempty" yaml:"dependsOn,omitempty"`

	// Description provides documentation for the field
	Description string `json:"description,omitempty" yaml:"description,omitempty"`

	// Items defines the schema for array items
	Items *FieldSchema `json:"items,omitempty" yaml:"items,omitempty"`

	// Properties defines the schema for object properties
	Properties []FieldSchema `json:"properties,omitempty" yaml:"properties,omitempty"`
}

// Transformation defines a field transformation
type Transformation struct {
	// Field is the field to transform
	Field string `json:"field" yaml:"field"`

	// Type is the transformation type (unit_conversion, format, computed)
	Type string `json:"type" yaml:"type"`

	// From is the source unit/format
	From string `json:"from,omitempty" yaml:"from,omitempty"`

	// To is the target unit/format
	To string `json:"to,omitempty" yaml:"to,omitempty"`

	// Formula is a formula for computed fields
	Formula string `json:"formula,omitempty" yaml:"formula,omitempty"`
}

// LoadConfig loads the resource configuration from a file
func LoadConfig(path string) (*ResourceConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.Wrap(err, "failed to read config file")
	}

	var config ResourceConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, errors.Wrap(err, "failed to unmarshal config")
	}

	// Set default HTTP method
	for name, schema := range config.Resources {
		if schema.Method == "" {
			schema.Method = "POST"
		}
		if schema.IDField == "" {
			schema.IDField = "id"
		}
		config.Resources[name] = schema
	}

	return &config, nil
}

// LoadConfigFromBytes loads the resource configuration from bytes
func LoadConfigFromBytes(data []byte) (*ResourceConfig, error) {
	var config ResourceConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, errors.Wrap(err, "failed to unmarshal config")
	}

	// Set default HTTP method
	for name, schema := range config.Resources {
		if schema.Method == "" {
			schema.Method = "POST"
		}
		if schema.IDField == "" {
			schema.IDField = "id"
		}
		config.Resources[name] = schema
	}

	return &config, nil
}

// GetResourceSchema returns the schema for a specific resource type
func (c *ResourceConfig) GetResourceSchema(resourceType string) (*ResourceSchema, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	schema, exists := c.Resources[resourceType]
	if !exists {
		return nil, fmt.Errorf("resource type %q not found in configuration", resourceType)
	}

	return &schema, nil
}

// UpdateResourceSchema updates the schema for a specific resource type
func (c *ResourceConfig) UpdateResourceSchema(resourceType string, schema ResourceSchema) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.Resources == nil {
		c.Resources = make(map[string]ResourceSchema)
	}
	c.Resources[resourceType] = schema
}

// MarshalJSON implements json.Marshaler
func (c *ResourceConfig) MarshalJSON() ([]byte, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	type Alias ResourceConfig
	return json.Marshal((*Alias)(c))
}

// UnmarshalJSON implements json.Unmarshaler
func (c *ResourceConfig) UnmarshalJSON(data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	type Alias ResourceConfig
	return json.Unmarshal(data, (*Alias)(c))
}
