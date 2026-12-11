package system

import (
	"errors"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// TemplateRenderer caches parsed templates only in production.
type TemplateRenderer struct {
	Directory   string
	Environment string

	mu        sync.RWMutex
	templates map[string]*template.Template
}

func NewTemplateRenderer(directory, environment string) *TemplateRenderer {
	if directory == "" {
		directory = filepath.Join("app", "Views")
	}
	return &TemplateRenderer{
		Directory:   directory,
		Environment: environment,
		templates:   make(map[string]*template.Template),
	}
}

func (r *TemplateRenderer) Render(writer http.ResponseWriter, name string, data any) error {
	return r.renderFiles(writer, []string{name}, name, data)
}

// RenderLayout renders a view inside a layout. The view and partial files should
// define named templates referenced by the layout.
func (r *TemplateRenderer) RenderLayout(writer http.ResponseWriter, layout, view string, data any) error {
	return r.RenderLayoutWithPartials(writer, layout, view, nil, data)
}

func (r *TemplateRenderer) RenderLayoutWithPartials(writer http.ResponseWriter, layout, view string, partials []string, data any) error {
	names := make([]string, 0, len(partials)+2)
	names = append(names, layout, view)
	names = append(names, partials...)
	return r.renderFiles(writer, names, layout, data)
}

// RenderPartial renders a named view file independently.
func (r *TemplateRenderer) RenderPartial(writer http.ResponseWriter, name string, data any) error {
	return r.Render(writer, name, data)
}

// RenderToWriter renders a template to an io.Writer.
func (r *TemplateRenderer) RenderToWriter(writer interface{ Write([]byte) (int, error) }, name string, data any) error {
	path, err := r.resolvePath(name)
	if err != nil {
		return err
	}
	tmpl, err := r.template([]string{path})
	if err != nil {
		return err
	}
	return tmpl.ExecuteTemplate(writer, filepath.Base(name), data)
}

func (r *TemplateRenderer) renderFiles(writer http.ResponseWriter, names []string, executeName string, data any) error {
	paths := make([]string, 0, len(names))
	for _, name := range names {
		path, err := r.resolvePath(name)
		if err != nil {
			return err
		}
		paths = append(paths, path)
	}
	tmpl, err := r.template(paths)
	if err != nil {
		return err
	}
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	return tmpl.ExecuteTemplate(writer, filepath.Base(executeName), data)
}

func (r *TemplateRenderer) resolvePath(name string) (string, error) {
	cleanName := filepath.Clean(name)
	if name == "" || filepath.IsAbs(name) || cleanName == ".." || strings.HasPrefix(cleanName, ".."+string(filepath.Separator)) {
		return "", errors.New("template path escapes the configured view directory")
	}
	root, err := filepath.Abs(r.Directory)
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, cleanName)
	relative, err := filepath.Rel(root, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errors.New("template path escapes the configured view directory")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		resolvedRoot, rootErr := filepath.EvalSymlinks(root)
		if rootErr != nil {
			return "", rootErr
		}
		relative, err = filepath.Rel(resolvedRoot, resolved)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return "", errors.New("template path escapes the configured view directory")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return path, nil
}

func (r *TemplateRenderer) template(paths []string) (*template.Template, error) {
	if !r.isProduction() {
		return template.ParseFiles(paths...)
	}

	cacheKey := strings.Join(paths, "\x00")
	r.mu.RLock()
	tmpl, exists := r.templates[cacheKey]
	r.mu.RUnlock()
	if exists {
		return tmpl, nil
	}

	parsed, err := template.ParseFiles(paths...)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	if tmpl, exists = r.templates[cacheKey]; exists {
		r.mu.Unlock()
		return tmpl, nil
	}
	r.templates[cacheKey] = parsed
	r.mu.Unlock()
	return parsed, nil
}

func (r *TemplateRenderer) isProduction() bool {
	return strings.EqualFold(strings.TrimSpace(r.Environment), "production")
}
