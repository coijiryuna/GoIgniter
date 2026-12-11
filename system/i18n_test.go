package system

import "testing"

func TestTranslatorUsesLocaleAndFallback(t *testing.T) {
	translator := NewTranslator("en")
	if err := translator.Add("en", map[string]string{"greeting": "Hello %s"}); err != nil {
		t.Fatal(err)
	}
	if err := translator.Add("id-ID", map[string]string{"greeting": "Halo %s"}); err != nil {
		t.Fatal(err)
	}
	if got := translator.T("id-ID", "greeting", "Go"); got != "Halo Go" {
		t.Fatalf("translation = %q", got)
	}
	if got := translator.T("fr", "greeting", "Go"); got != "Hello Go" {
		t.Fatalf("fallback translation = %q", got)
	}
	if got := translator.T("en", "missing"); got != "missing" {
		t.Fatalf("missing translation = %q", got)
	}
}
