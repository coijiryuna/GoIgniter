package system

import (
	"encoding/json"
	"net/http"
)

// APIResponse represents a standardized API response.
type APIResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message,omitempty"`
	Data    any         `json:"data,omitempty"`
	Errors  []string    `json:"errors,omitempty"`
	Meta    *APIMeta    `json:"meta,omitempty"`
}

// APIMeta contains pagination and other metadata.
type APIMeta struct {
	Page       int `json:"page,omitempty"`
	PerPage    int `json:"per_page,omitempty"`
	Total      int `json:"total,omitempty"`
	TotalPages int `json:"total_pages,omitempty"`
}

// SuccessResponse creates a success response.
func SuccessResponse(w http.ResponseWriter, status int, data any, message ...string) error {
	resp := APIResponse{
		Success: true,
		Data:    data,
	}
	if len(message) > 0 {
		resp.Message = message[0]
	}
	return WriteJSON(w, status, resp)
}

// ErrorResponse creates an error response.
func ErrorResponse(w http.ResponseWriter, status int, errors ...string) error {
	resp := APIResponse{
		Success: false,
	}
	if len(errors) > 0 {
		resp.Errors = errors
		if len(errors) == 1 {
			resp.Message = errors[0]
		}
	}
	return WriteJSON(w, status, resp)
}

// PaginatedResponse creates a paginated response.
func PaginatedResponse(w http.ResponseWriter, status int, data any, meta APIMeta, message ...string) error {
	resp := APIResponse{
		Success: true,
		Data:    data,
		Meta:    &meta,
	}
	if len(message) > 0 {
		resp.Message = message[0]
	}
	return WriteJSON(w, status, resp)
}

// WriteJSON writes a JSON response.
func WriteJSON(w http.ResponseWriter, status int, data any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(data)
}

// BaseController helper methods for API responses
func (c *BaseController) SuccessJSON(status int, data any, message ...string) error {
	return SuccessResponse(c.Writer, status, data, message...)
}

func (c *BaseController) ErrorJSON(status int, errors ...string) error {
	return ErrorResponse(c.Writer, status, errors...)
}

func (c *BaseController) PaginatedJSON(status int, data any, meta APIMeta, message ...string) error {
	return PaginatedResponse(c.Writer, status, data, meta, message...)
}