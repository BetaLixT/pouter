package pouter

import (
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"reflect"
	"strconv"
	"strings"
	"time"
)

type fieldSource int

const (
	sourceBody fieldSource = iota
	sourcePath
	sourceQuery
	sourceHeader
	sourceFile
)

// File holds the contents of an uploaded multipart file.
type File struct {
	Filename    string
	ContentType string
	Content     []byte
}

type fieldBinding struct {
	index      int         // Field index in the struct
	name       string      // Parameter name (from tag)
	source     fieldSource // Where the value comes from
	fieldType  reflect.Type
	isPointer  bool // True if field is a pointer (optional)
	isRequired bool // True if field is required
	omitEmpty  bool // True if json tag has omitempty
}

// requestBinder contains pre-computed binding information for a request type
type requestBinder struct {
	bindings      []fieldBinding
	hasBodyFields bool
	hasFileFields bool
	bodyType      reflect.Type // Type for body-only fields (nil if no body fields)
}

// analyzeRequestType analyzes a request struct type and returns binding information
// This is called at registration time, not request time
func analyzeRequestType(t reflect.Type) *requestBinder {
	if t == nil || t.Kind() != reflect.Struct {
		return &requestBinder{}
	}

	// Handle pointer to struct
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}

	binder := &requestBinder{
		bindings: make([]fieldBinding, 0, t.NumField()),
	}

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)

		// Skip unexported fields
		if !field.IsExported() {
			continue
		}

		binding := fieldBinding{
			index:     i,
			fieldType: field.Type,
			isPointer: field.Type.Kind() == reflect.Ptr,
		}

		// Check for path tag
		if pathTag := field.Tag.Get("path"); pathTag != "" {
			binding.source = sourcePath
			binding.name = pathTag
			binding.isRequired = !binding.isPointer
			binder.bindings = append(binder.bindings, binding)
			continue
		}

		// Check for query tag
		if queryTag := field.Tag.Get("query"); queryTag != "" {
			binding.source = sourceQuery
			binding.name = queryTag
			binding.isRequired = !binding.isPointer
			binder.bindings = append(binder.bindings, binding)
			continue
		}

		if fileTag := field.Tag.Get("file"); fileTag != "" {
			binding.source = sourceFile
			binding.name = fileTag
			binding.isRequired = !binding.isPointer
			binder.bindings = append(binder.bindings, binding)
			binder.hasFileFields = true
			continue
		}

		// Check for header tag
		if headerTag := field.Tag.Get("header"); headerTag != "" {
			binding.source = sourceHeader
			binding.name = headerTag
			binding.isRequired = !binding.isPointer
			binder.bindings = append(binder.bindings, binding)
			continue
		}

		// Default to body source
		jsonTag := field.Tag.Get("json")
		if jsonTag == "-" {
			continue
		}

		binding.source = sourceBody
		if jsonTag != "" {
			parts := strings.Split(jsonTag, ",")
			binding.name = parts[0]
			for _, opt := range parts[1:] {
				if opt == "omitempty" {
					binding.omitEmpty = true
				}
			}
		} else {
			binding.name = field.Name
		}
		binding.isRequired = !binding.isPointer && !binding.omitEmpty
		binder.bindings = append(binder.bindings, binding)
		binder.hasBodyFields = true
	}

	if binder.hasBodyFields {
		binder.bodyType = t
	}

	return binder
}

// bindRequest binds values from various sources to a request struct
// Returns the populated struct value
func bindRequest(binder *requestBinder, t reflect.Type, pathParams map[string]string, queryParams map[string][]string, headers map[string][]string, body []byte, form *multipart.Form) (reflect.Value, error) {
	// Handle pointer to struct
	isPtr := t.Kind() == reflect.Ptr
	if isPtr {
		t = t.Elem()
	}

	// Create new instance
	val := reflect.New(t).Elem()

	// First, unmarshal body fields if present
	if binder.hasBodyFields && len(body) > 0 {
		if err := json.Unmarshal(body, val.Addr().Interface()); err != nil {
			return reflect.Value{}, fmt.Errorf("invalid request body: %w", err)
		}
	}

	// Then bind non-body fields (path, query, header, file)
	for _, binding := range binder.bindings {
		if binding.source == sourceBody {
			continue
		}

		// File fields are handled separately
		if binding.source == sourceFile {
			if form == nil {
				if binding.isRequired {
					return reflect.Value{}, fmt.Errorf("missing required file: %s", binding.name)
				}
				continue
			}
			files, ok := form.File[binding.name]
			if !ok || len(files) == 0 {
				if binding.isRequired {
					return reflect.Value{}, fmt.Errorf("missing required file: %s", binding.name)
				}
				continue
			}
			fh := files[0]
			f, err := fh.Open()
			if err != nil {
				return reflect.Value{}, fmt.Errorf("failed to open uploaded file %s: %w", binding.name, err)
			}
			content, err := io.ReadAll(f)
			f.Close()
			if err != nil {
				return reflect.Value{}, fmt.Errorf("failed to read uploaded file %s: %w", binding.name, err)
			}
			fileVal := File{
				Filename:    fh.Filename,
				ContentType: fh.Header.Get("Content-Type"),
				Content:     content,
			}
			field := val.Field(binding.index)
			if binding.isPointer {
				ptr := reflect.New(reflect.TypeOf(File{}))
				ptr.Elem().Set(reflect.ValueOf(fileVal))
				field.Set(ptr)
			} else {
				field.Set(reflect.ValueOf(fileVal))
			}
			continue
		}

		var strValue string
		var found bool

		switch binding.source {
		case sourcePath:
			strValue, found = pathParams[binding.name]
		case sourceQuery:
			if values, ok := queryParams[binding.name]; ok && len(values) > 0 {
				strValue = values[0]
				found = true
			}
		case sourceHeader:
			if values, ok := headers[binding.name]; ok && len(values) > 0 {
				strValue = values[0]
				found = true
			}
		}

		if !found {
			if binding.isRequired {
				return reflect.Value{}, fmt.Errorf("missing required %s parameter: %s", sourceToString(binding.source), binding.name)
			}
			continue
		}

		field := val.Field(binding.index)
		if err := setFieldValue(field, strValue, binding.isPointer); err != nil {
			return reflect.Value{}, fmt.Errorf("invalid %s parameter %s: %w", sourceToString(binding.source), binding.name, err)
		}
	}

	if isPtr {
		ptr := reflect.New(t)
		ptr.Elem().Set(val)
		return ptr, nil
	}

	return val, nil
}

// setFieldValue sets a field's value from a string, with type coercion
func setFieldValue(field reflect.Value, strValue string, isPointer bool) error {
	fieldType := field.Type()

	// Handle pointer types
	if isPointer {
		if strValue == "" {
			return nil // Leave as nil
		}
		// Create new value and set it
		elemType := fieldType.Elem()
		newVal := reflect.New(elemType)
		if err := setValueFromString(newVal.Elem(), strValue); err != nil {
			return err
		}
		field.Set(newVal)
		return nil
	}

	return setValueFromString(field, strValue)
}

// setValueFromString converts a string to the appropriate type and sets the value
func setValueFromString(val reflect.Value, strValue string) error {
	switch val.Kind() {
	case reflect.String:
		val.SetString(strValue)

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		i, err := strconv.ParseInt(strValue, 10, 64)
		if err != nil {
			return fmt.Errorf("cannot convert %q to integer", strValue)
		}
		val.SetInt(i)

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		u, err := strconv.ParseUint(strValue, 10, 64)
		if err != nil {
			return fmt.Errorf("cannot convert %q to unsigned integer", strValue)
		}
		val.SetUint(u)

	case reflect.Float32, reflect.Float64:
		f, err := strconv.ParseFloat(strValue, 64)
		if err != nil {
			return fmt.Errorf("cannot convert %q to float", strValue)
		}
		val.SetFloat(f)

	case reflect.Bool:
		b, err := strconv.ParseBool(strValue)
		if err != nil {
			return fmt.Errorf("cannot convert %q to boolean", strValue)
		}
		val.SetBool(b)

	case reflect.Struct:
		if val.Type() == reflect.TypeOf(time.Time{}) {
			t, err := time.Parse(time.RFC3339, strValue)
			if err != nil {
				return fmt.Errorf("cannot convert %q to time (expected RFC3339)", strValue)
			}
			val.Set(reflect.ValueOf(t))
		} else {
			return fmt.Errorf("unsupported type %s for parameter binding", val.Type())
		}

	default:
		return fmt.Errorf("unsupported type %s for parameter binding", val.Kind())
	}

	return nil
}

func sourceToString(s fieldSource) string {
	switch s {
	case sourcePath:
		return "path"
	case sourceQuery:
		return "query"
	case sourceHeader:
		return "header"
	case sourceFile:
		return "file"
	default:
		return "body"
	}
}

// getPathParamBindings returns the names of path parameters from bindings
func getPathParamBindings(binder *requestBinder) []string {
	var names []string
	for _, b := range binder.bindings {
		if b.source == sourcePath {
			names = append(names, b.name)
		}
	}
	return names
}

// getQueryParamBindings returns query parameter bindings
func getQueryParamBindings(binder *requestBinder) []fieldBinding {
	var bindings []fieldBinding
	for _, b := range binder.bindings {
		if b.source == sourceQuery {
			bindings = append(bindings, b)
		}
	}
	return bindings
}

// getHeaderBindings returns header bindings
func getHeaderBindings(binder *requestBinder) []fieldBinding {
	var bindings []fieldBinding
	for _, b := range binder.bindings {
		if b.source == sourceHeader {
			bindings = append(bindings, b)
		}
	}
	return bindings
}

// getFileBindings returns File bindings
func getFileBindings(binder *requestBinder) []fieldBinding {
	var bindings []fieldBinding
	for _, b := range binder.bindings {
		if b.source == sourceFile {
			bindings = append(bindings, b)
		}
	}
	return bindings
}

// getBodyBindings returns body field bindings
func getBodyBindings(binder *requestBinder) []fieldBinding {
	var bindings []fieldBinding
	for _, b := range binder.bindings {
		if b.source == sourceBody {
			bindings = append(bindings, b)
		}
	}
	return bindings
}
