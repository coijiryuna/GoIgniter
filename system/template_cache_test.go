package system

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestTemplateRendererReloadsTemplatesInDevelopment(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "page.html")
	if err := os.WriteFile(path, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	renderer := NewTemplateRenderer(directory, "development")

	first := httptest.NewRecorder()
	if err := renderer.Render(first, "page.html", nil); err != nil {
		t.Fatal(err)
	}
	if first.Body.String() != "first" {
		t.Fatalf("unexpected first render: %q", first.Body.String())
	}

	if err := os.WriteFile(path, []byte("updated"), 0600); err != nil {
		t.Fatal(err)
	}
	second := httptest.NewRecorder()
	if err := renderer.Render(second, "page.html", nil); err != nil {
		t.Fatal(err)
	}
	if second.Body.String() != "updated" {
		t.Fatalf("development renderer should reload templates, got %q", second.Body.String())
	}
}

func TestTemplateRendererCachesTemplatesInProduction(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "page.html")
	if err := os.WriteFile(path, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	renderer := NewTemplateRenderer(directory, "production")

	first := httptest.NewRecorder()
	if err := renderer.Render(first, "page.html", nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("updated"), 0600); err != nil {
		t.Fatal(err)
	}
	second := httptest.NewRecorder()
	if err := renderer.Render(second, "page.html", nil); err != nil {
		t.Fatal(err)
	}
	if second.Body.String() != "first" {
		t.Fatalf("production renderer should reuse the parsed template, got %q", second.Body.String())
	}
}

func TestTemplateRendererRejectsPathsOutsideDirectory(t *testing.T) {
	renderer := NewTemplateRenderer(t.TempDir(), "development")
	if err := renderer.Render(httptest.NewRecorder(), "../secret.txt", nil); err == nil {
		t.Fatal("template paths outside the view directory should be rejected")
	}
}

func TestTemplateRendererComposesLayoutViewAndPartials(t *testing.T) {
	directory := t.TempDir()
	files := map[string]string{
		"layout.html": `<html><body>{{template "content" .}}{{template "footer" .}}</body></html>`,
		"page.html":   `{{define "content"}}<main>{{.Message}}</main>{{end}}`,
		"footer.html": `{{define "footer"}}<footer>{{.Footer}}</footer>{{end}}`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	renderer := NewTemplateRenderer(directory, "production")
	response := httptest.NewRecorder()
	err := renderer.RenderLayoutWithPartials(response, "layout.html", "page.html", []string{"footer.html"}, map[string]string{
		"Message": "hello",
		"Footer":  "goodbye",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := response.Body.String(), "<html><body><main>hello</main><footer>goodbye</footer></body></html>"; got != want {
		t.Fatalf("unexpected composed template: got %q want %q", got, want)
	}
}

func TestTemplateRendererRejectsSymlinkEscape(t *testing.T) {
	directory := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.html")
	if err := os.WriteFile(outside, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(directory, "external.html")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks are unavailable: %v", err)
	}
	renderer := NewTemplateRenderer(directory, "development")
	if err := renderer.Render(httptest.NewRecorder(), "external.html", nil); err == nil {
		t.Fatal("template symlinks outside the configured view directory should be rejected")
	}
}
