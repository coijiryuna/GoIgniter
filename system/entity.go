package system

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// BaseEntity provides data mapping, change tracking, and hydration for entities.
type BaseEntity struct {
	owner    any
	original map[string]any
	changed  map[string]struct{}
}

// Init binds the entity to its containing struct.
func (e *BaseEntity) Init(owner any) {
	e.owner = owner
	e.original = make(map[string]any)
	e.changed = make(map[string]struct{})
}

func (e *BaseEntity) ensureOwner(owner any) {
	if e.owner == nil {
		e.Init(owner)
	}
}

// Fill writes attributes from a map and marks changed fields.
func (e *BaseEntity) Fill(owner any, attributes map[string]any) error {
	e.ensureOwner(owner)
	for name, value := range attributes {
		if err := e.Set(owner, name, value); err != nil {
			return err
		}
	}
	return nil
}

// Hydrate loads database data without marking fields as changed.
func (e *BaseEntity) Hydrate(owner any, attributes map[string]any) error {
	e.ensureOwner(owner)
	e.changed = make(map[string]struct{})

	for name, value := range attributes {
		if err := e.set(owner, name, value, false); err != nil {
			return err
		}
	}
	e.original = e.ToMap(owner)
	return nil
}

// Set writes an attribute and marks it as changed.
func (e *BaseEntity) Set(owner any, name string, value any) error {
	e.ensureOwner(owner)
	return e.set(owner, name, value, true)
}

func (e *BaseEntity) set(owner any, name string, value any, markChanged bool) error {
	field, column, found := findEntityField(owner, name)
	if !found {
		return fmt.Errorf("entity field %q is not defined", name)
	}

	converted, err := convertEntityValue(field.Type(), value)
	if err != nil {
		return fmt.Errorf("invalid value for %s: %w", name, err)
	}
	field.Set(converted)

	if markChanged {
		e.changed[column] = struct{}{}
	}
	return nil
}

// Get returns an entity attribute.
func (e *BaseEntity) Get(owner any, name string) (any, bool) {
	field, column, found := findEntityField(owner, name)
	if !found {
		return nil, false
	}
	return field.Interface(), column != ""
}

// ToMap converts entity fields to database column names.
func (e *BaseEntity) ToMap(owner any) map[string]any {
	result := make(map[string]any)
	value := reflect.ValueOf(owner)
	if value.Kind() == reflect.Ptr {
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return result
	}

	structType := value.Type()
	for i := 0; i < value.NumField(); i++ {
		structField := structType.Field(i)
		if !structField.IsExported() {
			continue
		}

		column := entityColumnName(structField)
		if column == "-" || column == "" {
			continue
		}
		if strings.EqualFold(structField.Name, "BaseEntity") ||
			structField.Type == reflect.TypeOf(BaseEntity{}) {
			continue
		}
		result[column] = value.Field(i).Interface()
	}
	return result
}

// HasChanges reports whether any entity fields changed after hydration.
func (e *BaseEntity) HasChanges() bool {
	return len(e.changed) > 0
}

// ChangedFields returns the database column names changed by Set or Fill.
func (e *BaseEntity) ChangedFields() []string {
	fields := make([]string, 0, len(e.changed))
	for field := range e.changed {
		fields = append(fields, field)
	}
	return fields
}

// ResetChanges clears change tracking and updates the original snapshot.
func (e *BaseEntity) ResetChanges(owner any) {
	e.original = e.ToMap(owner)
	e.changed = make(map[string]struct{})
}

func findEntityField(owner any, name string) (reflect.Value, string, bool) {
	value := reflect.ValueOf(owner)
	if value.Kind() == reflect.Ptr {
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return reflect.Value{}, "", false
	}

	structType := value.Type()
	requested := strings.TrimSpace(name)
	for i := 0; i < value.NumField(); i++ {
		structField := structType.Field(i)
		if !structField.IsExported() {
			continue
		}

		column := entityColumnName(structField)
		if column == "-" || column == "" {
			continue
		}
		if strings.EqualFold(column, requested) ||
			strings.EqualFold(structField.Name, requested) ||
			strings.EqualFold(snakeCase(structField.Name), requested) {
			return value.Field(i), column, true
		}
	}
	return reflect.Value{}, "", false
}

func entityColumnName(field reflect.StructField) string {
	if tag := field.Tag.Get("db"); tag != "" {
		parts := strings.Split(tag, ",")
		if parts[0] != "" {
			return parts[0]
		}
	}
	if jsonTag := field.Tag.Get("json"); jsonTag != "" {
		parts := strings.Split(jsonTag, ",")
		if parts[0] != "" {
			return parts[0]
		}
	}
	if field.Type == reflect.TypeOf(BaseEntity{}) ||
		strings.EqualFold(field.Name, "BaseEntity") {
		return ""
	}
	return snakeCase(field.Name)
}

func snakeCase(value string) string {
	var result strings.Builder
	runes := []rune(value)
	for i, r := range runes {
		if i > 0 && r >= 'A' && r <= 'Z' {
			result.WriteByte('_')
		}
		result.WriteRune(r)
	}
	return strings.ToLower(result.String())
}

func convertEntityValue(fieldType reflect.Type, value any) (reflect.Value, error) {
	if value == nil {
		zero := reflect.Zero(fieldType)
		return zero, nil
	}

	current := reflect.ValueOf(value)
	if current.Type().AssignableTo(fieldType) {
		return current, nil
	}
	if current.Type().ConvertibleTo(fieldType) {
		return current.Convert(fieldType), nil
	}

	text := ""
	switch v := value.(type) {
	case []byte:
		text = string(v)
	case string:
		text = v
	default:
		text = fmt.Sprintf("%v", v)
	}

	switch fieldType.Kind() {
	case reflect.String:
		return reflect.ValueOf(text).Convert(fieldType), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		number, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return reflect.Value{}, err
		}
		converted := reflect.New(fieldType).Elem()
		converted.SetInt(number)
		return converted, nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		number, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			return reflect.Value{}, err
		}
		converted := reflect.New(fieldType).Elem()
		converted.SetUint(number)
		return converted, nil
	case reflect.Bool:
		number, err := strconv.ParseBool(text)
		if err != nil {
			return reflect.Value{}, err
		}
		return reflect.ValueOf(number).Convert(fieldType), nil
	default:
		return reflect.Value{}, fmt.Errorf("unsupported entity type %s", fieldType)
	}
}
