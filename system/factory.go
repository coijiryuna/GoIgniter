package system

import (
	"math/rand"
	"reflect"
	"strings"
	"sync"
	"time"
)

// Factory generates test data for models and entities.
type Factory struct {
	mu            sync.RWMutex
	definitions   map[reflect.Type]*FactoryDefinition
	sequences     map[string]int
	globalState   map[string]any
}

// FactoryDefinition holds the configuration for generating a type.
type FactoryDefinition struct {
	modelType     reflect.Type
	attrs         map[string]FactoryAttr
	afterCreate   []func(any) error
	afterMake     []func(any) error
}

// FactoryAttr represents an attribute generator.
type FactoryAttr func() any

// NewFactory creates a new factory instance.
func NewFactory() *Factory {
	return &Factory{
		definitions: make(map[reflect.Type]*FactoryDefinition),
		sequences:   make(map[string]int),
		globalState: make(map[string]any),
	}
}

// Define registers a factory definition for a type.
func (f *Factory) Define(modelType reflect.Type, attrs map[string]FactoryAttr) *FactoryBuilder {
	f.mu.Lock()
	defer f.mu.Unlock()

	def := &FactoryDefinition{
		modelType: modelType,
		attrs:     attrs,
	}
	f.definitions[modelType] = def
	return &FactoryBuilder{factory: f, definition: def}
}

// DefineModel is a convenience method for defining factories for struct types.
func (f *Factory) DefineModel(model any, attrs map[string]FactoryAttr) *FactoryBuilder {
	return f.Define(reflect.TypeOf(model), attrs)
}

// Make creates an instance without persisting.
func (f *Factory) Make(modelType reflect.Type, overrides ...map[string]any) (any, error) {
	f.mu.RLock()
	def, ok := f.definitions[modelType]
	f.mu.RUnlock()

	if !ok {
		return nil, ErrFactoryNotDefined{Type: modelType}
	}

	instance := reflect.New(modelType).Elem()
	overrideMap := mergeOverrides(overrides...)

	for fieldName, attr := range def.attrs {
		if val, ok := overrideMap[fieldName]; ok {
			setField(instance, fieldName, val)
		} else {
			setField(instance, fieldName, attr())
		}
	}

	// Run afterMake hooks
	for _, hook := range def.afterMake {
		if err := hook(instance.Addr().Interface()); err != nil {
			return nil, err
		}
	}

	return instance.Addr().Interface(), nil
}

// MakeOne creates a single instance without persisting.
func (f *Factory) MakeOne(modelType reflect.Type, overrides ...map[string]any) (any, error) {
	return f.Make(modelType, overrides...)
}

// MakeMany creates multiple instances without persisting.
func (f *Factory) MakeMany(modelType reflect.Type, count int, overrides ...map[string]any) ([]any, error) {
	results := make([]any, 0, count)
	for i := 0; i < count; i++ {
		instance, err := f.Make(modelType, overrides...)
		if err != nil {
			return nil, err
		}
		results = append(results, instance)
	}
	return results, nil
}

// Create creates an instance and persists it using the model's Save method.
func (f *Factory) Create(modelType reflect.Type, model any, overrides ...map[string]any) (any, error) {
	instance, err := f.Make(modelType, overrides...)
	if err != nil {
		return nil, err
	}

	// Try to call Save method if the model has BaseModel
	if saver, ok := model.(interface{ Save(any) (int64, error) }); ok {
		_, err = saver.Save(instance)
		if err != nil {
			return nil, err
		}
	}

	f.mu.RLock()
	def, ok := f.definitions[modelType]
	f.mu.RUnlock()
	if ok {
		for _, hook := range def.afterCreate {
			if err := hook(instance); err != nil {
				return nil, err
			}
		}
	}

	return instance, nil
}

// CreateOne creates a single instance and persists it.
func (f *Factory) CreateOne(modelType reflect.Type, model any, overrides ...map[string]any) (any, error) {
	return f.Create(modelType, model, overrides...)
}

// CreateMany creates multiple instances and persists them.
func (f *Factory) CreateMany(modelType reflect.Type, model any, count int, overrides ...map[string]any) ([]any, error) {
	results := make([]any, 0, count)
	for i := 0; i < count; i++ {
		instance, err := f.Create(modelType, model, overrides...)
		if err != nil {
			return nil, err
		}
		results = append(results, instance)
	}
	return results, nil
}

// Sequence generates a unique integer for the given key.
func (f *Factory) Sequence(key string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sequences[key]++
	return f.sequences[key]
}

// ResetSequence resets a sequence counter.
func (f *Factory) ResetSequence(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.sequences, key)
}

// SetGlobalState sets a global state value accessible in factories.
func (f *Factory) SetGlobalState(key string, value any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.globalState[key] = value
}

// GetGlobalState gets a global state value.
func (f *Factory) GetGlobalState(key string) (any, bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	val, ok := f.globalState[key]
	return val, ok
}

// FactoryBuilder provides a fluent interface for defining factories.
type FactoryBuilder struct {
	factory    *Factory
	definition *FactoryDefinition
}

// AfterCreate registers a hook to run after Create.
func (b *FactoryBuilder) AfterCreate(hook func(any) error) *FactoryBuilder {
	b.definition.afterCreate = append(b.definition.afterCreate, hook)
	return b
}

// AfterMake registers a hook to run after Make.
func (b *FactoryBuilder) AfterMake(hook func(any) error) *FactoryBuilder {
	b.definition.afterMake = append(b.definition.afterMake, hook)
	return b
}

// DefaultFactory is the global factory instance.
var DefaultFactory = NewFactory()

// Define is a convenience function for the default factory.
func Define(modelType reflect.Type, attrs map[string]FactoryAttr) *FactoryBuilder {
	return DefaultFactory.Define(modelType, attrs)
}

// DefineModel is a convenience function for the default factory.
func DefineModel(model any, attrs map[string]FactoryAttr) *FactoryBuilder {
	return DefaultFactory.DefineModel(model, attrs)
}

// Make is a convenience function for the default factory.
func Make(modelType reflect.Type, overrides ...map[string]any) (any, error) {
	return DefaultFactory.Make(modelType, overrides...)
}

// MakeOne is a convenience function for the default factory.
func MakeOne(modelType reflect.Type, overrides ...map[string]any) (any, error) {
	return DefaultFactory.MakeOne(modelType, overrides...)
}

// MakeMany is a convenience function for the default factory.
func MakeMany(modelType reflect.Type, count int, overrides ...map[string]any) ([]any, error) {
	return DefaultFactory.MakeMany(modelType, count, overrides...)
}

// Create is a convenience function for the default factory.
func Create(modelType reflect.Type, model any, overrides ...map[string]any) (any, error) {
	return DefaultFactory.Create(modelType, model, overrides...)
}

// CreateOne is a convenience function for the default factory.
func CreateOne(modelType reflect.Type, model any, overrides ...map[string]any) (any, error) {
	return DefaultFactory.CreateOne(modelType, model, overrides...)
}

// CreateMany is a convenience function for the default factory.
func CreateMany(modelType reflect.Type, model any, count int, overrides ...map[string]any) ([]any, error) {
	return DefaultFactory.CreateMany(modelType, model, count, overrides...)
}

// Sequence is a convenience function for the default factory.
func Sequence(key string) int {
	return DefaultFactory.Sequence(key)
}

// ResetSequence is a convenience function for the default factory.
func ResetSequence(key string) {
	DefaultFactory.ResetSequence(key)
}

// Built-in attribute generators

// RandomString generates a random string of given length.
func RandomString(length int) FactoryAttr {
	return func() any {
		const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
		b := make([]byte, length)
		for i := range b {
			b[i] = chars[rand.Intn(len(chars))]
		}
		return string(b)
	}
}

// RandomEmail generates a random email.
func RandomEmail() FactoryAttr {
	return func() any {
		return RandomString(8)().(string) + "@example.com"
	}
}

// RandomInt generates a random integer in range [min, max].
func RandomInt(min, max int) FactoryAttr {
	return func() any {
		return rand.Intn(max-min+1) + min
	}
}

// RandomFloat generates a random float in range [min, max].
func RandomFloat(min, max float64) FactoryAttr {
	return func() any {
		return min + rand.Float64()*(max-min)
	}
}

// RandomBool generates a random boolean.
func RandomBool() FactoryAttr {
	return func() any {
		return rand.Intn(2) == 1
	}
}

// RandomChoice picks a random value from choices.
func RandomChoice(choices ...any) FactoryAttr {
	return func() any {
		return choices[rand.Intn(len(choices))]
	}
}

// Now returns current time.
func Now() FactoryAttr {
	return func() any {
		return time.Now()
	}
}

// TimeOffset returns current time plus offset.
func TimeOffset(duration time.Duration) FactoryAttr {
	return func() any {
		return time.Now().Add(duration)
	}
}

// UUID generates a random UUID-like string.
func UUID() FactoryAttr {
	return func() any {
		b := make([]byte, 16)
		rand.Read(b)
		return strings.ToLower(string(b))
	}
}

// IncrementingInt generates incrementing integers.
func IncrementingInt(start int) FactoryAttr {
	counter := start - 1
	return func() any {
		counter++
		return counter
	}
}

// StaticValue returns a constant value.
func StaticValue(val any) FactoryAttr {
	return func() any {
		return val
	}
}

// Helper functions

func mergeOverrides(overrides ...map[string]any) map[string]any {
	result := make(map[string]any)
	for _, o := range overrides {
		for k, v := range o {
			result[k] = v
		}
	}
	return result
}

func setField(instance reflect.Value, fieldName string, value any) {
	field := instance.FieldByName(fieldName)
	if !field.IsValid() || !field.CanSet() {
		return
	}

	val := reflect.ValueOf(value)
	if val.Type().AssignableTo(field.Type()) {
		field.Set(val)
	} else if val.Type().ConvertibleTo(field.Type()) {
		field.Set(val.Convert(field.Type()))
	}
}

// ErrFactoryNotDefined is returned when a factory is not defined for a type.
type ErrFactoryNotDefined struct {
	Type reflect.Type
}

func (e ErrFactoryNotDefined) Error() string {
	return "factory not defined for type: " + e.Type.String()
}

// ClearAllDefinitions removes all factory definitions.
func (f *Factory) ClearAllDefinitions() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.definitions = make(map[reflect.Type]*FactoryDefinition)
}