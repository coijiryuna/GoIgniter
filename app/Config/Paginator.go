package config

import (

	"goigniter/system"
)

type PaginatorConfig struct {
	DefaultPerPage int
	MaxPerPage     int
}

func loadPaginatorConfig() (PaginatorConfig, error) {
	defaultPerPage, err := envInt("paginator.default_per_page", 20)
	if err != nil {
		return PaginatorConfig{}, err
	}

	maxPerPage, err := envInt("paginator.max_per_page", 1000)
	if err != nil {
		return PaginatorConfig{}, err
	}

	return PaginatorConfig{
		DefaultPerPage: defaultPerPage,
		MaxPerPage:     maxPerPage,
	}, nil
}

func (c PaginatorConfig) NewPaginator(currentPage, total int) *system.Paginator {
	perPage := c.DefaultPerPage
	if perPage < 1 {
		perPage = 20
	}
	if perPage > c.MaxPerPage {
		perPage = c.MaxPerPage
	}
	return system.NewPaginator(currentPage, perPage, total)
}