package system

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Paginator provides pagination helpers with query string preservation.
type Paginator struct {
	CurrentPage int
	PerPage     int
	Total       int
	TotalPages  int
	BaseURL     string
	QueryParams url.Values
}

// NewPaginator creates a new paginator.
func NewPaginator(currentPage, perPage, total int) *Paginator {
	if currentPage < 1 {
		currentPage = 1
	}
	if perPage < 1 {
		perPage = 20
	}
	if perPage > 1000 {
		perPage = 1000
	}

	totalPages := total / perPage
	if total%perPage > 0 {
		totalPages++
	}
	if totalPages < 1 {
		totalPages = 1
	}

	if currentPage > totalPages {
		currentPage = totalPages
	}

	return &Paginator{
		CurrentPage: currentPage,
		PerPage:     perPage,
		Total:       total,
		TotalPages:  totalPages,
		QueryParams: make(url.Values),
	}
}

// SetBaseURL sets the base URL for pagination links.
func (p *Paginator) SetBaseURL(baseURL string) *Paginator {
	p.BaseURL = baseURL
	return p
}

// SetQueryParams sets query parameters to preserve in pagination links.
func (p *Paginator) SetQueryParams(params url.Values) *Paginator {
	p.QueryParams = params
	return p
}

// AddQueryParam adds a query parameter.
func (p *Paginator) AddQueryParam(key, value string) *Paginator {
	p.QueryParams.Add(key, value)
	return p
}

// HasPrev returns true if there is a previous page.
func (p *Paginator) HasPrev() bool {
	return p.CurrentPage > 1
}

// HasNext returns true if there is a next page.
func (p *Paginator) HasNext() bool {
	return p.CurrentPage < p.TotalPages
}

// PrevPage returns the previous page number.
func (p *Paginator) PrevPage() int {
	if p.HasPrev() {
		return p.CurrentPage - 1
	}
	return 1
}

// NextPage returns the next page number.
func (p *Paginator) NextPage() int {
	if p.HasNext() {
		return p.CurrentPage + 1
	}
	return p.TotalPages
}

// FirstPage returns the first page number.
func (p *Paginator) FirstPage() int {
	return 1
}

// LastPage returns the last page number.
func (p *Paginator) LastPage() int {
	return p.TotalPages
}

// PageNumbers returns a slice of page numbers to display.
func (p *Paginator) PageNumbers(window int) []int {
	if window < 1 {
		window = 5
	}

	start := p.CurrentPage - window/2
	if start < 1 {
		start = 1
	}

	end := start + window - 1
	if end > p.TotalPages {
		end = p.TotalPages
		start = end - window + 1
		if start < 1 {
			start = 1
		}
	}

	numbers := make([]int, 0, end-start+1)
	for i := start; i <= end; i++ {
		numbers = append(numbers, i)
	}
	return numbers
}

// URL generates a URL for a given page number.
func (p *Paginator) URL(page int) string {
	params := url.Values{}
	for k, v := range p.QueryParams {
		for _, val := range v {
			params.Add(k, val)
		}
	}
	params.Set("page", strconv.Itoa(page))
	params.Set("per_page", strconv.Itoa(p.PerPage))

	if p.BaseURL == "" {
		return "?" + params.Encode()
	}

	separator := "?"
	if strings.Contains(p.BaseURL, "?") {
		separator = "&"
	}
	return p.BaseURL + separator + params.Encode()
}

// PrevURL returns the URL for the previous page.
func (p *Paginator) PrevURL() string {
	if !p.HasPrev() {
		return ""
	}
	return p.URL(p.PrevPage())
}

// NextURL returns the URL for the next page.
func (p *Paginator) NextURL() string {
	if !p.HasNext() {
		return ""
	}
	return p.URL(p.NextPage())
}

// FirstURL returns the URL for the first page.
func (p *Paginator) FirstURL() string {
	return p.URL(1)
}

// LastURL returns the URL for the last page.
func (p *Paginator) LastURL() string {
	return p.URL(p.TotalPages)
}

// Info returns pagination info string.
func (p *Paginator) Info() string {
	start := (p.CurrentPage-1)*p.PerPage + 1
	end := p.CurrentPage * p.PerPage
	if end > p.Total {
		end = p.Total
	}
	if p.Total == 0 {
		return "No results"
	}
	return fmt.Sprintf("Showing %d to %d of %d results", start, end, p.Total)
}

// FromPageResult creates a paginator from a PageResult.
func FromPageResult(pageResult *PageResult, baseURL string, queryParams url.Values) *Paginator {
	p := NewPaginator(pageResult.Page, pageResult.PerPage, int(pageResult.Total))
	p.SetBaseURL(baseURL)
	if queryParams != nil {
		p.SetQueryParams(queryParams)
	}
	return p
}