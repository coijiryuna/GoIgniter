package system

import (
	"html/template"
	"testing"
)

func TestViewCellRegistry_RegisterAndRender(t *testing.T) {
	registry := NewViewCellRegistry()

	registry.Register("greeting", func(params map[string]any) (any, error) {
		name, _ := params["name"].(string)
		if name == "" {
			name = "World"
		}
		return map[string]any{"Name": name}, nil
	}, "")

	result, err := registry.Render("greeting", map[string]any{"name": "John"})
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	if !stringsContain(string(result), "John") {
		t.Errorf("Expected John in result, got %s", result)
	}
}

func TestViewCellRegistry_UnregisteredCell(t *testing.T) {
	registry := NewViewCellRegistry()

	_, err := registry.Render("nonexistent", nil)
	if err == nil {
		t.Error("Expected error for unregistered cell")
	}
}

func TestViewCellRegistry_HandlerError(t *testing.T) {
	registry := NewViewCellRegistry()

	registry.Register("error-cell", func(params map[string]any) (any, error) {
		return nil, fmtError("handler error")
	}, "")

	_, err := registry.Render("error-cell", nil)
	if err == nil {
		t.Error("Expected error from handler")
	}
}

func TestViewCellBuilder(t *testing.T) {
	builder := NewViewCell("test-cell")
	builder.Handler(func(params map[string]any) (any, error) {
		return map[string]any{"Value": 42}, nil
	})
	builder.Register()

	result, err := DefaultViewCellRegistry.Render("test-cell", nil)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	if !stringsContain(string(result), "42") {
		t.Errorf("Expected 42 in result, got %s", result)
	}
}

func TestViewCellFuncs(t *testing.T) {
	registry := NewViewCellRegistry()
	registry.Register("test-func", func(params map[string]any) (any, error) {
		return params, nil
	}, "")

	// Temporarily use this registry
	old := DefaultViewCellRegistry
	DefaultViewCellRegistry = registry
	defer func() { DefaultViewCellRegistry = old }()

	funcs := ViewCellFuncs()
	fn, ok := funcs["view_cell"]
	if !ok {
		t.Fatal("view_cell func not found")
	}

	result, err := fn.(func(string, ...any) (template.HTML, error))("test-func", "key", "value")
	if err != nil {
		t.Fatalf("view_cell func failed: %v", err)
	}
	if !stringsContain(string(result), "value") {
		t.Errorf("Expected value in result, got %s", result)
	}
}

func TestReflectiveViewCell(t *testing.T) {
	type MyCell struct{}
	_ = &MyCell{}

	handler := func(params map[string]any) (any, error) {
		return map[string]any{"Message": "Hello from reflective cell"}, nil
	}

	DefaultViewCellRegistry.Register("reflective-cell", handler, "")

	result, err := DefaultViewCellRegistry.Render("reflective-cell", nil)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	if !stringsContain(string(result), "Hello from reflective cell") {
		t.Errorf("Expected message in result, got %s", result)
	}
}

func stringsContain(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func fmtError(msg string) error {
	return &testError{msg: msg}
}

type testError struct {
	msg string
}

func (e *testError) Error() string {
	return e.msg
}