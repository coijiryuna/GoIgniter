package system

import (
	"net/http"
	"strings"
)

// ContentNegotiator determines the response format based on Accept header.
type ContentNegotiator struct{}

// NewContentNegotiator creates a new content negotiator.
func NewContentNegotiator() *ContentNegotiator {
	return &ContentNegotiator{}
}

// Negotiate determines the best response format from Accept header.
func (n *ContentNegotiator) Negotiate(r *http.Request) string {
	accept := r.Header.Get("Accept")
	if accept == "" {
		return "html"
	}

	// Parse Accept header
	accept = strings.ToLower(accept)

	// Check for specific formats
	if strings.Contains(accept, "application/json") {
		return "json"
	}
	if strings.Contains(accept, "application/xml") || strings.Contains(accept, "text/xml") {
		return "xml"
	}
	if strings.Contains(accept, "text/plain") {
		return "text"
	}
	if strings.Contains(accept, "text/html") {
		return "html"
	}

	// Default to HTML for browsers
	if strings.Contains(accept, "*/*") {
		return "html"
	}

	return "html"
}

// IsJSON checks if the request prefers JSON.
func (n *ContentNegotiator) IsJSON(r *http.Request) bool {
	return n.Negotiate(r) == "json"
}

// IsXML checks if the request prefers XML.
func (n *ContentNegotiator) IsXML(r *http.Request) bool {
	return n.Negotiate(r) == "xml"
}

// IsHTML checks if the request prefers HTML.
func (n *ContentNegotiator) IsHTML(r *http.Request) bool {
	return n.Negotiate(r) == "html"
}

// DefaultContentNegotiator is the global instance.
var DefaultContentNegotiator = NewContentNegotiator()

// NegotiateFormat is a convenience function.
func NegotiateFormat(r *http.Request) string {
	return DefaultContentNegotiator.Negotiate(r)
}

// IsJSONRequest is a convenience function.
func IsJSONRequest(r *http.Request) bool {
	return DefaultContentNegotiator.IsJSON(r)
}

// IsXMLRequest is a convenience function.
func IsXMLRequest(r *http.Request) bool {
	return DefaultContentNegotiator.IsXML(r)
}

// IsHTMLRequest is a convenience function.
func IsHTMLRequest(r *http.Request) bool {
	return DefaultContentNegotiator.IsHTML(r)
}