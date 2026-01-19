package pouter

import (
	"reflect"
	"strings"
)

type SchemaGenerator struct {
	definitions map[reflect.Type]*Schema
	nameToType  map[string]reflect.Type
}

func NewSchemaGenerator() *SchemaGenerator {
	return &SchemaGenerator{
		definitions: make(map[reflect.Type]*Schema),
		nameToType:  make(map[string]reflect.Type),
	}
}

func (g *SchemaGenerator) Generate(t reflect.Type) (*Schema, string) {
	return g.generateSchema(t, true)
}

func (g *SchemaGenerator) GetDefinitions() map[string]*Schema {
	result := make(map[string]*Schema)
	for t, schema := range g.definitions {
		name := g.typeName(t)
		result[name] = schema
	}
	return result
}

func (g *SchemaGenerator) generateSchema(t reflect.Type, allowRef bool) (*Schema, string) {
	// Dereference pointer types
	if t.Kind() == reflect.Ptr {
		schema, name := g.generateSchema(t.Elem(), allowRef)
		schema.Nullable = true
		return schema, name
	}

	// Check if we already have this type defined
	if allowRef && t.Kind() == reflect.Struct && t.Name() != "" {
		if _, exists := g.definitions[t]; exists {
			name := g.typeName(t)
			return &Schema{Ref: "#/components/schemas/" + name}, name
		}
	}

	switch t.Kind() {
	case reflect.Bool:
		return &Schema{Type: "boolean"}, ""

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32:
		return &Schema{Type: "integer", Format: "int32"}, ""

	case reflect.Int64, reflect.Uint64:
		return &Schema{Type: "integer", Format: "int64"}, ""

	case reflect.Float32:
		return &Schema{Type: "number", Format: "float"}, ""

	case reflect.Float64:
		return &Schema{Type: "number", Format: "double"}, ""

	case reflect.String:
		return &Schema{Type: "string"}, ""

	case reflect.Slice, reflect.Array:
		itemSchema, _ := g.generateSchema(t.Elem(), true)
		return &Schema{Type: "array", Items: itemSchema}, ""

	case reflect.Map:
		// Maps become objects with additionalProperties
		valueSchema, _ := g.generateSchema(t.Elem(), true)
		return &Schema{
			Type: "object",
			// Note: additionalProperties would go here but we're keeping it simple
			Properties: map[string]*Schema{
				"additionalProperties": valueSchema,
			},
		}, ""

	case reflect.Struct:
		return g.generateStructSchema(t)

	case reflect.Interface:
		// Empty interface becomes any type
		return &Schema{}, ""

	default:
		return &Schema{Type: "string"}, ""
	}
}

func (g *SchemaGenerator) generateStructSchema(t reflect.Type) (*Schema, string) {
	// Handle time.Time specially
	if t.PkgPath() == "time" && t.Name() == "Time" {
		return &Schema{Type: "string", Format: "date-time"}, ""
	}

	// Skip Empty type - it represents no body
	if t.Name() == "Empty" && t.NumField() == 0 {
		return nil, ""
	}

	name := g.typeName(t)

	// Create a placeholder to handle recursive types
	schema := &Schema{
		Type:       "object",
		Properties: make(map[string]*Schema),
	}

	// Register before processing fields to handle recursion
	if t.Name() != "" {
		g.definitions[t] = schema
		g.nameToType[name] = t
	}

	var required []string

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)

		// Skip unexported fields
		if !field.IsExported() {
			continue
		}

		// Get JSON tag for field name
		jsonTag := field.Tag.Get("json")
		if jsonTag == "-" {
			continue
		}

		fieldName := field.Name
		omitEmpty := false
		if jsonTag != "" {
			parts := strings.Split(jsonTag, ",")
			if parts[0] != "" {
				fieldName = parts[0]
			}
			for _, part := range parts[1:] {
				if part == "omitempty" {
					omitEmpty = true
				}
			}
		}

		// Generate schema for field type
		fieldSchema, _ := g.generateSchema(field.Type, true)

		// Apply struct tags for additional schema properties
		g.applyFieldTags(fieldSchema, field)

		schema.Properties[fieldName] = fieldSchema

		// Determine if field is required
		if reqTag := field.Tag.Get("required"); reqTag == "true" {
			required = append(required, fieldName)
		} else if !omitEmpty && field.Type.Kind() != reflect.Ptr {
			// Non-pointer fields without omitempty are required by default
			// But we'll be conservative and only mark explicitly required fields
		}
	}

	if len(required) > 0 {
		schema.Required = required
	}

	// Return reference for named types
	if t.Name() != "" {
		return &Schema{Ref: "#/components/schemas/" + name}, name
	}

	return schema, ""
}

func (g *SchemaGenerator) applyFieldTags(schema *Schema, field reflect.StructField) {
	// Description tag
	if desc := field.Tag.Get("description"); desc != "" {
		schema.Description = desc
	}

	// Format tag
	if format := field.Tag.Get("format"); format != "" {
		schema.Format = format
	}

	// Enum tag (comma-separated values)
	if enum := field.Tag.Get("enum"); enum != "" {
		values := strings.Split(enum, ",")
		schema.Enum = make([]any, len(values))
		for i, v := range values {
			schema.Enum[i] = strings.TrimSpace(v)
		}
	}

	// Pattern tag for string validation
	if pattern := field.Tag.Get("pattern"); pattern != "" {
		schema.Pattern = pattern
	}

	// Example tag
	if example := field.Tag.Get("example"); example != "" {
		// Note: we're not setting this on Schema as it's usually on MediaType
		// but we could add an Example field to Schema if needed
	}
}

func (g *SchemaGenerator) typeName(t reflect.Type) string {
	if t.Name() == "" {
		return "AnonymousType"
	}

	// Use package path to avoid collisions
	if t.PkgPath() != "" {
		// Extract just the package name, not full path
		parts := strings.Split(t.PkgPath(), "/")
		pkg := parts[len(parts)-1]
		// Only prefix if not main package
		if pkg != "main" {
			return pkg + "_" + t.Name()
		}
	}

	return t.Name()
}
