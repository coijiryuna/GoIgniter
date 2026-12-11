package system

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"sync"
)

// BaseController provides shared helpers for application controllers.
type BaseController struct {
	Writer  http.ResponseWriter
	Request *http.Request
	Params  map[string]string
}

var (
	defaultTemplateRendererMu sync.RWMutex
	defaultTemplateRenderer   = NewTemplateRenderer(filepath.Join("app", "Views"), "development")
)

func ConfigureDefaultTemplateRenderer(directory, environment string) {
	renderer := NewTemplateRenderer(directory, environment)
	defaultTemplateRendererMu.Lock()
	defaultTemplateRenderer = renderer
	defaultTemplateRendererMu.Unlock()
}

func currentTemplateRenderer() *TemplateRenderer {
	defaultTemplateRendererMu.RLock()
	defer defaultTemplateRendererMu.RUnlock()
	return defaultTemplateRenderer
}

// RenderView renders an HTML template from app/Views.
func (c *BaseController) RenderView(name string, data any) error {
	return currentTemplateRenderer().Render(c.Writer, name, data)
}

// RenderLayout renders a view through a named layout.
func (c *BaseController) RenderLayout(layout, view string, data any) error {
	return currentTemplateRenderer().RenderLayout(c.Writer, layout, view, data)
}

// RenderLayoutWithPartials renders a view and partial definitions through a layout.
func (c *BaseController) RenderLayoutWithPartials(layout, view string, partials []string, data any) error {
	return currentTemplateRenderer().RenderLayoutWithPartials(c.Writer, layout, view, partials, data)
}

// RenderPartial renders a view file independently.
func (c *BaseController) RenderPartial(name string, data any) error {
	return currentTemplateRenderer().RenderPartial(c.Writer, name, data)
}

// JSON sends a JSON response.
func (c *BaseController) JSON(status int, data any) error {
	c.Writer.Header().Set("Content-Type", "application/json")
	c.Writer.WriteHeader(status)
	return json.NewEncoder(c.Writer).Encode(data)
}

// UserAgent returns the parsed user agent from the request.
func (c *BaseController) UserAgent() *UserAgent {
	return NewUserAgent(c.Request.UserAgent())
}

// Param returns a dynamic route parameter.
func (c *BaseController) Param(name string) string {
	if c.Params == nil {
		return ""
	}
	return c.Params[name]
}
