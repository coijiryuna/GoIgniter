package docs

import (
	"embed"
	"net/http"
)

//go:embed index.html index_id.html
var content embed.FS

// ServeIndex serves the embedded project documentation.
func ServeIndex(writer http.ResponseWriter, request *http.Request) {
	http.ServeFileFS(writer, request, content, "index.html")
}

// ServeIndonesian serves the Indonesian version of the documentation.
func ServeIndonesian(writer http.ResponseWriter, request *http.Request) {
	http.ServeFileFS(writer, request, content, "index_id.html")
}