package system

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// DataTablesRequest represents a DataTables server-side request.
type DataTablesRequest struct {
	Draw     int                    `json:"draw"`
	Start    int                    `json:"start"`
	Length   int                    `json:"length"`
	Search   DataTablesSearch       `json:"search"`
	Order    []DataTablesOrder      `json:"order"`
	Columns  []DataTablesColumn     `json:"columns"`
}

// DataTablesSearch represents search parameters.
type DataTablesSearch struct {
	Value string `json:"value"`
	Regex bool   `json:"regex"`
}

// DataTablesOrder represents ordering parameters.
type DataTablesOrder struct {
	Column int    `json:"column"`
	Dir    string `json:"dir"`
}

// DataTablesColumn represents column parameters.
type DataTablesColumn struct {
	Data       string `json:"data"`
	Name       string `json:"name"`
	Searchable bool   `json:"searchable"`
	Orderable  bool   `json:"orderable"`
	Search     DataTablesSearch `json:"search"`
}

// DataTablesResponse represents a DataTables server-side response.
type DataTablesResponse struct {
	Draw            int           `json:"draw"`
	RecordsTotal    int           `json:"recordsTotal"`
	RecordsFiltered int           `json:"recordsFiltered"`
	Data            []any         `json:"data"`
	Error           string        `json:"error,omitempty"`
}

// DataTablesProcessor processes DataTables requests.
type DataTablesProcessor struct {
	Columns []string
}

// NewDataTablesProcessor creates a new processor.
func NewDataTablesProcessor(columns []string) *DataTablesProcessor {
	return &DataTablesProcessor{Columns: columns}
}

// ParseRequest parses a DataTables request from HTTP request.
func (p *DataTablesProcessor) ParseRequest(r *http.Request) (*DataTablesRequest, error) {
	req := &DataTablesRequest{}

	// Parse draw
	if v := r.FormValue("draw"); v != "" {
		draw, _ := strconv.Atoi(v)
		req.Draw = draw
	}

	// Parse start
	if v := r.FormValue("start"); v != "" {
		start, _ := strconv.Atoi(v)
		req.Start = start
	}

	// Parse length
	if v := r.FormValue("length"); v != "" {
		length, _ := strconv.Atoi(v)
		req.Length = length
	}
	if req.Length <= 0 {
		req.Length = 10
	}
	if req.Length > 1000 {
		req.Length = 1000
	}

	// Parse search
	req.Search.Value = r.FormValue("search[value]")
	req.Search.Regex = r.FormValue("search[regex]") == "true"

	// Parse order
	i := 0
	for {
		col := r.FormValue(fmt.Sprintf("order[%d][column]", i))
		if col == "" {
			break
		}
		colIdx, _ := strconv.Atoi(col)
		dir := r.FormValue(fmt.Sprintf("order[%d][dir]", i))
		if dir == "" {
			dir = "asc"
		}
		req.Order = append(req.Order, DataTablesOrder{Column: colIdx, Dir: dir})
		i++
	}

	// Parse columns
	i = 0
	for {
		data := r.FormValue(fmt.Sprintf("columns[%d][data]", i))
		if data == "" && i > 0 {
			// Check if we've reached the end
			if r.FormValue(fmt.Sprintf("columns[%d][name]", i)) == "" {
				break
			}
		}
		if data == "" && r.FormValue(fmt.Sprintf("columns[%d][name]", i)) == "" && i > len(p.Columns) {
			break
		}

		col := DataTablesColumn{
			Data:       data,
			Name:       r.FormValue(fmt.Sprintf("columns[%d][name]", i)),
			Searchable: r.FormValue(fmt.Sprintf("columns[%d][searchable]", i)) == "true",
			Orderable:  r.FormValue(fmt.Sprintf("columns[%d][orderable]", i)) == "true",
		}
		col.Search.Value = r.FormValue(fmt.Sprintf("columns[%d][search][value]", i))
		col.Search.Regex = r.FormValue(fmt.Sprintf("columns[%d][search][regex]", i)) == "true"

		req.Columns = append(req.Columns, col)
		i++
		if i > 100 {
			break
		}
	}

	return req, nil
}

// Process processes data for DataTables.
func (p *DataTablesProcessor) Process(req *DataTablesRequest, data []map[string]any) *DataTablesResponse {
	resp := &DataTablesResponse{
		Draw:         req.Draw,
		RecordsTotal: len(data),
	}

	// Filter data
	filtered := p.filterData(data, req)
	resp.RecordsFiltered = len(filtered)

	// Sort data
	p.sortData(filtered, req)

	// Paginate
	start := req.Start
	if start > len(filtered) {
		start = len(filtered)
	}
	end := start + req.Length
	if end > len(filtered) {
		end = len(filtered)
	}
	if req.Length == -1 {
		start = 0
		end = len(filtered)
	}

	pageData := filtered[start:end]

	// Convert to []any
	result := make([]any, len(pageData))
	for i, row := range pageData {
		result[i] = row
	}
	resp.Data = result

	return resp
}

// filterData filters data based on search.
func (p *DataTablesProcessor) filterData(data []map[string]any, req *DataTablesRequest) []map[string]any {
	if req.Search.Value == "" {
		// Check column-specific searches
		hasColumnSearch := false
		for _, col := range req.Columns {
			if col.Search.Value != "" {
				hasColumnSearch = true
				break
			}
		}
		if !hasColumnSearch {
			return data
		}
	}

	filtered := make([]map[string]any, 0)
	for _, row := range data {
		match := true

		// Global search
		if req.Search.Value != "" {
			match = false
			for _, col := range p.Columns {
				if val, ok := row[col]; ok {
					if strings.Contains(strings.ToLower(fmt.Sprintf("%v", val)), strings.ToLower(req.Search.Value)) {
						match = true
						break
					}
				}
			}
		}

		// Column-specific search
		if match {
			for i, col := range req.Columns {
				if col.Search.Value == "" {
					continue
				}
				if i >= len(p.Columns) {
					continue
				}
				colName := p.Columns[i]
				if val, ok := row[colName]; ok {
					if !strings.Contains(strings.ToLower(fmt.Sprintf("%v", val)), strings.ToLower(col.Search.Value)) {
						match = false
						break
					}
				}
			}
		}

		if match {
			filtered = append(filtered, row)
		}
	}

	return filtered
}

// sortData sorts data based on order.
func (p *DataTablesProcessor) sortData(data []map[string]any, req *DataTablesRequest) {
	if len(req.Order) == 0 {
		return
	}

	sort.Slice(data, func(i, j int) bool {
		for _, order := range req.Order {
			if order.Column >= len(p.Columns) {
				continue
			}
			colName := p.Columns[order.Column]
			valI := data[i][colName]
			valJ := data[j][colName]

			// Compare values
			cmp := compareValues(valI, valJ)
			if cmp == 0 {
				continue
			}

			if order.Dir == "desc" {
				return cmp > 0
			}
			return cmp < 0
		}
		return false
	})
}

func compareValues(a, b any) int {
	// Try numeric comparison
	aStr := fmt.Sprintf("%v", a)
	bStr := fmt.Sprintf("%v", b)

	aFloat, errA := strconv.ParseFloat(aStr, 64)
	bFloat, errB := strconv.ParseFloat(bStr, 64)

	if errA == nil && errB == nil {
		if aFloat < bFloat {
			return -1
		}
		if aFloat > bFloat {
			return 1
		}
		return 0
	}

	// String comparison
	if aStr < bStr {
		return -1
	}
	if aStr > bStr {
		return 1
	}
	return 0
}

// WriteResponse writes a DataTables response as JSON.
func (p *DataTablesProcessor) WriteResponse(w http.ResponseWriter, resp *DataTablesResponse) error {
	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(resp)
}

// ProcessAndRespond processes a request and writes the response.
func (p *DataTablesProcessor) ProcessAndRespond(w http.ResponseWriter, r *http.Request, data []map[string]any) error {
	req, err := p.ParseRequest(r)
	if err != nil {
		return err
	}
	resp := p.Process(req, data)
	return p.WriteResponse(w, resp)
}

// DataTablesColumnDef defines a column for DataTables.
type DataTablesColumnDef struct {
	Title    string
	Data     string
	Orderable bool
	Searchable bool
	Width    string
	Class    string
	Render   string
}

// DataTablesConfig holds DataTables configuration.
type DataTablesConfig struct {
	Processing bool
	ServerSide bool
	PageLength int
	LengthMenu []int
	Order      [][]any
	Language   map[string]string
}

// DefaultDataTablesConfig returns default configuration.
func DefaultDataTablesConfig() DataTablesConfig {
	return DataTablesConfig{
		Processing: true,
		ServerSide: true,
		PageLength: 10,
		LengthMenu: []int{10, 25, 50, 100},
	}
}

// ToJSON converts config to JSON for frontend.
func (c DataTablesConfig) ToJSON() string {
	data, _ := json.Marshal(c)
	return string(data)
}