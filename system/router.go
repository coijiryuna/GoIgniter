package system

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Handler is a controller callback receiving the BaseController.
type Handler func(*BaseController)

type HTTPErrorHandler func(http.ResponseWriter, *http.Request, int)

type Route struct {
	Name    string
	Method  string
	Path    string
	Pattern *regexp.Regexp
	Params  []string
	Handler Handler
	Filters []string
}

// Router registers routes and applies filters.
type Router struct {
	routes              []Route
	namedRoutes         map[string]Route
	filters             map[string]Filter
	globalBeforeFilters []string
	globalAfterFilters  []string
	errorHandler        HTTPErrorHandler
}

// SetErrorHandler installs the HTTP error renderer used for unmatched routes
// and unsupported methods.
func (r *Router) SetErrorHandler(handler HTTPErrorHandler) {
	r.errorHandler = handler
}

// Routes returns a copy of registered routes for inspection tools.
func (r *Router) Routes() []Route {
	return append([]Route(nil), r.routes...)
}

func (r *Router) Filters() map[string]Filter {
	filters := make(map[string]Filter, len(r.filters))
	for name, filter := range r.filters {
		filters[name] = filter
	}
	return filters
}

func NewRouter() *Router {
	return &Router{
		namedRoutes: make(map[string]Route),
		filters:     make(map[string]Filter),
	}
}

// Get registers a GET route, for example router.Get("/", handler).
func (r *Router) Get(path string, handler Handler, filters ...string) {
	r.AddRoute(http.MethodGet, path, handler, filters...)
}

// Post registers a POST route.
func (r *Router) Post(path string, handler Handler, filters ...string) {
	r.AddRoute(http.MethodPost, path, handler, filters...)
}

// Put registers a PUT route.
func (r *Router) Put(path string, handler Handler, filters ...string) {
	r.AddRoute(http.MethodPut, path, handler, filters...)
}

// Delete registers a DELETE route.
func (r *Router) Delete(path string, handler Handler, filters ...string) {
	r.AddRoute(http.MethodDelete, path, handler, filters...)
}

// Patch registers a PATCH route.
func (r *Router) Patch(path string, handler Handler, filters ...string) {
	r.AddRoute(http.MethodPatch, path, handler, filters...)
}

// Head registers a HEAD route.
func (r *Router) Head(path string, handler Handler, filters ...string) {
	r.AddRoute(http.MethodHead, path, handler, filters...)
}

// Options registers an OPTIONS route.
func (r *Router) Options(path string, handler Handler, filters ...string) {
	r.AddRoute(http.MethodOptions, path, handler, filters...)
}

// AddNamedRoute registers a route with a stable name for URL generation.
func (r *Router) AddNamedRoute(name, method, path string, handler Handler, filters ...string) error {
	name = strings.TrimSpace(name)
	method = strings.ToUpper(strings.TrimSpace(method))
	if r.namedRoutes == nil {
		r.namedRoutes = make(map[string]Route)
	}
	if name == "" || method == "" || handler == nil {
		return fmt.Errorf("route name, method, and handler are required")
	}
	if _, exists := r.namedRoutes[name]; exists {
		return fmt.Errorf("route name %q is already registered", name)
	}
	parameters := make(map[string]struct{})
	for _, segment := range strings.Split(strings.Trim(path, "/"), "/") {
		if !strings.HasPrefix(segment, ":") {
			continue
		}
		parameter := strings.TrimPrefix(segment, ":")
		if !routeParameterPattern.MatchString(parameter) {
			return fmt.Errorf("invalid route parameter %q", segment)
		}
		if _, exists := parameters[parameter]; exists {
			return fmt.Errorf("duplicate route parameter %q", parameter)
		}
		parameters[parameter] = struct{}{}
	}
	route := newRoute(name, method, path, handler, filters...)
	r.routes = append(r.routes, route)
	r.namedRoutes[name] = route
	return nil
}

var routeParameterPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func (r *Router) URLFor(name string, params map[string]string) (string, error) {
	route, exists := r.namedRoutes[name]
	if !exists {
		return "", fmt.Errorf("named route %q does not exist", name)
	}
	used := make(map[string]struct{}, len(route.Params))
	segments := strings.Split(strings.Trim(route.Path, "/"), "/")
	for index, segment := range segments {
		if !strings.HasPrefix(segment, ":") {
			continue
		}
		key := strings.TrimPrefix(segment, ":")
		value, ok := params[key]
		if !ok || value == "" {
			return "", fmt.Errorf("missing value for route parameter %q", key)
		}
		if strings.ContainsAny(value, `/\`) {
			return "", fmt.Errorf("route parameter %q must be a single path segment", key)
		}
		segments[index] = url.PathEscape(value)
		used[key] = struct{}{}
	}
	extra := make(map[string]string)
	for key, value := range params {
		if _, ok := used[key]; !ok {
			extra[key] = value
		}
	}
	if len(extra) != 0 {
		return "", fmt.Errorf("unexpected URL parameters: %s", strings.Join(sortedMapKeys(extra), ", "))
	}
	path := strings.Join(segments, "/")
	if path == "" {
		return "/", nil
	}
	return "/" + path, nil
}

func sortedMapKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (r *Router) AddRoute(method, path string, handler Handler, filters ...string) {
	method = strings.ToUpper(strings.TrimSpace(method))
	r.routes = append(r.routes, newRoute("", method, path, handler, filters...))
}

func newRoute(name, method, path string, handler Handler, filters ...string) Route {
	params := make([]string, 0)
	expression := "^"
	segments := strings.Split(strings.Trim(path, "/"), "/")

	for i, segment := range segments {
		if i > 0 {
			expression += "/"
		}
		if strings.HasPrefix(segment, ":") {
			name := strings.TrimPrefix(segment, ":")
			params = append(params, name)
			expression += `([^/]+)`
		} else {
			expression += regexp.QuoteMeta(segment)
		}
	}
	expression += "/?$"

	return Route{
		Name:    name,
		Method:  method,
		Path:    path,
		Pattern: regexp.MustCompile(expression),
		Params:  params,
		Handler: handler,
		Filters: filters,
	}
}

// RegisterFilter registers a named filter.
func (r *Router) RegisterFilter(name string, filter Filter) {
	r.filters[name] = filter
}

// RegisterGlobalFilter applies a named filter before and after every matched route.
func (r *Router) RegisterGlobalFilter(name string) {
	r.RegisterGlobalBeforeFilter(name)
	r.RegisterGlobalAfterFilter(name)
}

// RegisterGlobalBeforeFilter applies a named filter before every matched route.
func (r *Router) RegisterGlobalBeforeFilter(name string) {
	r.globalBeforeFilters = append(r.globalBeforeFilters, name)
}

// RegisterGlobalAfterFilter applies a named filter after every matched route.
func (r *Router) RegisterGlobalAfterFilter(name string) {
	r.globalAfterFilters = append(r.globalAfterFilters, name)
}

// RegisterRoutes runs an explicit route configuration callback.
func (r *Router) RegisterRoutes(register func(*Router)) {
	register(r)
}
func (r *Router) Match(methods []string, path string, handler Handler, filters ...string) {
	for _, method := range methods {
		r.AddRoute(strings.ToUpper(method), path, handler, filters...)
	}
}

// Resource registers RESTful routes for a resource (index, show, create, update, delete).
func (r *Router) Resource(name string, handler Handler, filters ...string) {
	base := "/" + strings.Trim(name, "/")
	r.Get(base, handler, filters...)
	r.Get(base+"/:id", handler, filters...)
	r.Post(base, handler, filters...)
	r.Put(base+"/:id", handler, filters...)
	r.Patch(base+"/:id", handler, filters...)
	r.Delete(base+"/:id", handler, filters...)
}

// Group creates a route group with a common prefix and filters.
func (r *Router) Group(prefix string, register func(*Router), filters ...string) error {
	temp := NewRouter()
	temp.filters = r.filters
	register(temp)
	names := make(map[string]struct{})
	for _, route := range temp.routes {
		if route.Name == "" {
			continue
		}
		if _, exists := r.namedRoutes[route.Name]; exists {
			return fmt.Errorf("route name %q is already registered", route.Name)
		}
		if _, exists := names[route.Name]; exists {
			return fmt.Errorf("route name %q is already registered in group", route.Name)
		}
		names[route.Name] = struct{}{}
	}
	for _, route := range temp.routes {
		fullPath := prefix + route.Path
		if !strings.HasPrefix(fullPath, "/") {
			fullPath = "/" + fullPath
		}
		combinedFilters := append([]string{}, filters...)
		combinedFilters = append(combinedFilters, route.Filters...)
		if route.Name == "" {
			r.AddRoute(route.Method, fullPath, route.Handler, combinedFilters...)
			continue
		}
		if err := r.AddNamedRoute(route.Name, route.Method, fullPath, route.Handler, combinedFilters...); err != nil {
			return err
		}
	}
	return nil
}

// ServeHTTP dispatches the request to the matching route.
func (r *Router) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.Method == http.MethodOptions && containsString(r.globalBeforeFilters, "cors") {
		context := &RequestContext{Writer: writer, Request: request}
		if !r.runBeforeFilters(context, r.globalBeforeFilters) {
			return
		}
	}

	path := strings.Trim(request.URL.Path, "/")
	pathMatched := false
	allowedMethods := make(map[string]struct{})
	var selectedRoute *Route
	var selectedMatches []string
	var getRoute *Route
	var getMatches []string
	for _, route := range r.routes {
		matches := route.Pattern.FindStringSubmatch(path)
		if matches == nil {
			continue
		}
		pathMatched = true
		allowedMethods[route.Method] = struct{}{}
		if route.Method == http.MethodGet {
			getRoute = &route
			getMatches = matches
		}
		if route.Method == request.Method {
			selectedRoute = &route
			selectedMatches = matches
			break
		}
	}

	if selectedRoute == nil && request.Method == http.MethodHead && getRoute != nil {
		selectedRoute = getRoute
		selectedMatches = getMatches
	}
	if selectedRoute == nil {
		if !pathMatched {
			recordDebugRoute(request, "404 Not Found", nil)
			r.writeHTTPError(writer, request, http.StatusNotFound)
			return
		}
		allowedMethods[http.MethodOptions] = struct{}{}
		if _, exists := allowedMethods[http.MethodGet]; exists {
			allowedMethods[http.MethodHead] = struct{}{}
		}
		allow := make([]string, 0, len(allowedMethods))
		for method := range allowedMethods {
			allow = append(allow, method)
		}
		sort.Strings(allow)
		writer.Header().Set("Allow", strings.Join(allow, ", "))
		if request.Method == http.MethodOptions {
			writer.WriteHeader(http.StatusNoContent)
			return
		}
		recordDebugRoute(request, "405 Method Not Allowed", nil)
		r.writeHTTPError(writer, request, http.StatusMethodNotAllowed)
		return
	}

	selectedWriter := writer
	if request.Method == http.MethodHead {
		selectedWriter = headResponseWriter{ResponseWriter: writer}
	}
	params := make(map[string]string)
	for i, name := range selectedRoute.Params {
		params[name] = selectedMatches[i+1]
	}

	context := &RequestContext{
		Writer:  selectedWriter,
		Request: request,
		Params:  params,
	}

	names := append([]string{}, r.globalBeforeFilters...)
	names = append(names, selectedRoute.Filters...)
	debugFilters := append([]string{}, names...)
	debugFilters = append(debugFilters, r.globalAfterFilters...)
	recordDebugRoute(request, selectedRoute.Method+" "+selectedRoute.Path, debugFilters)
	if !r.runBeforeFilters(context, names) {
		return
	}

	baseController := &BaseController{
		Writer:  selectedWriter,
		Request: context.Request,
		Params:  params,
	}
	selectedRoute.Handler(baseController)
	names = append([]string{}, r.globalAfterFilters...)
	names = append(names, selectedRoute.Filters...)
	r.runAfterFilters(context, names)
}

func (r *Router) writeHTTPError(writer http.ResponseWriter, request *http.Request, status int) {
	if r.errorHandler != nil {
		r.errorHandler(writer, request, status)
		return
	}
	if status == http.StatusNotFound {
		http.NotFound(writer, request)
		return
	}
	http.Error(writer, http.StatusText(status), status)
}

type headResponseWriter struct {
	http.ResponseWriter
}

func (headResponseWriter) Write(data []byte) (int, error) {
	return len(data), nil
}

func containsString(values []string, match string) bool {
	for _, value := range values {
		if value == match {
			return true
		}
	}
	return false
}

func (r *Router) runBeforeFilters(context *RequestContext, names []string) bool {
	for _, name := range names {
		filter, exists := r.filters[name]
		if !exists {
			continue
		}
		if !filter.Before(context) {
			return false
		}
	}
	return true
}

func (r *Router) runAfterFilters(context *RequestContext, names []string) {
	for _, name := range names {
		if filter, exists := r.filters[name]; exists {
			filter.After(context)
		}
	}
}
