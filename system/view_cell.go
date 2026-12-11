package system

import (
	"fmt"
	"html/template"
	"reflect"
	"strings"
)

// ViewCell represents a reusable view component.
type ViewCell struct {
	Name     string
	Handler  func(map[string]any) (any, error)
	Template string
}

// ViewCellRegistry manages view cells.
type ViewCellRegistry struct {
	cells map[string]*ViewCell
}

// NewViewCellRegistry creates a new registry.
func NewViewCellRegistry() *ViewCellRegistry {
	return &ViewCellRegistry{
		cells: make(map[string]*ViewCell),
	}
}

// Register registers a view cell.
func (r *ViewCellRegistry) Register(name string, handler func(map[string]any) (any, error), template string) {
	r.cells[name] = &ViewCell{
		Name:     name,
		Handler:  handler,
		Template: template,
	}
}

// Render renders a view cell with the given parameters.
func (r *ViewCellRegistry) Render(name string, params map[string]any) (template.HTML, error) {
	cell, ok := r.cells[name]
	if !ok {
		return "", fmt.Errorf("view cell %q not registered", name)
	}

	data, err := cell.Handler(params)
	if err != nil {
		return "", err
	}

	// If no template, return data as string
	if cell.Template == "" {
		return template.HTML(fmt.Sprintf("%v", data)), nil
	}

	// Render template with data
	renderer := currentTemplateRenderer()
	if renderer == nil {
		return template.HTML(fmt.Sprintf("%v", data)), nil
	}

	var buf strings.Builder
	err = renderer.RenderToWriter(&buf, cell.Template, data)
	if err != nil {
		return "", err
	}

	return template.HTML(buf.String()), nil
}

// DefaultViewCellRegistry is the global registry.
var DefaultViewCellRegistry = NewViewCellRegistry()

// RegisterViewCell is a convenience function.
func RegisterViewCell(name string, handler func(map[string]any) (any, error), template string) {
	DefaultViewCellRegistry.Register(name, handler, template)
}

// RenderViewCell is a convenience function.
func RenderViewCell(name string, params map[string]any) (template.HTML, error) {
	return DefaultViewCellRegistry.Render(name, params)
}

// TemplateFuncs returns template functions for rendering view cells.
func ViewCellFuncs() template.FuncMap {
	return template.FuncMap{
		"view_cell": func(name string, params ...any) (template.HTML, error) {
			paramMap := make(map[string]any)
			for i := 0; i+1 < len(params); i += 2 {
				key, ok := params[i].(string)
				if !ok {
					continue
				}
				paramMap[key] = params[i+1]
			}
			return DefaultViewCellRegistry.Render(name, paramMap)
		},
	}
}

// ViewCellBuilder provides a fluent interface for defining view cells.
type ViewCellBuilder struct {
	name     string
	handler  func(map[string]any) (any, error)
	template string
}

// NewViewCell creates a new view cell builder.
func NewViewCell(name string) *ViewCellBuilder {
	return &ViewCellBuilder{name: name}
}

// Handler sets the cell handler.
func (b *ViewCellBuilder) Handler(handler func(map[string]any) (any, error)) *ViewCellBuilder {
	b.handler = handler
	return b
}

// Template sets the cell template.
func (b *ViewCellBuilder) Template(tpl string) *ViewCellBuilder {
	b.template = tpl
	return b
}

// Register registers the view cell.
func (b *ViewCellBuilder) Register() {
	if b.handler == nil {
		b.handler = func(params map[string]any) (any, error) {
			return params, nil
		}
	}
	DefaultViewCellRegistry.Register(b.name, b.handler, b.template)
}

// Class-based view cells
type ViewCellClass interface {
	Render(params map[string]any) (any, error)
}

// RegisterViewCellClass registers a view cell from a class.
func RegisterViewCellClass(name string, cell ViewCellClass, template string) {
	DefaultViewCellRegistry.Register(name, func(params map[string]any) (any, error) {
		return cell.Render(params)
	}, template)
}

// ReflectiveViewCell creates a view cell from a struct method.
func ReflectiveViewCell(name string, target any, methodName string, template string) {
	method := reflect.ValueOf(target).MethodByName(methodName)
	DefaultViewCellRegistry.Register(name, func(params map[string]any) (any, error) {
		args := []reflect.Value{reflect.ValueOf(params)}
		result := method.Call(args)
		if len(result) > 1 && !result[1].IsNil() {
			return nil, result[1].Interface().(error)
		}
		return result[0].Interface(), nil
	}, template)
}