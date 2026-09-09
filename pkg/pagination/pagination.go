package pagination

import (
	"net/http"
	"strconv"
)

const (
	DefaultPage  = 1
	DefaultLimit = 10
	MaxLimit     = 50
)

type Params struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
}

func (p Params) Offset() int {
	if p.Page <= 1 {
		return 0
	}

	return (p.Page - 1) * p.Limit
}

type Meta struct {
	Page        int  `json:"page"`
	Limit       int  `json:"limit"`
	TotalItems  int  `json:"totalItems"`
	TotalPages  int  `json:"totalPages"`
	HasNextPage bool `json:"hasNextPage"`
}

type PageResult[T any] struct {
	Items      []T  `json:"items"`
	Pagination Meta `json:"pagination"`
}

func FromRequest(r *http.Request) Params {
	page := DefaultPage
	limit := DefaultLimit

	if pageStr := r.URL.Query().Get("page"); pageStr != "" {
		if parsedPage, err := strconv.Atoi(pageStr); err == nil && parsedPage > 0 {
			page = parsedPage
		}
	}

	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if parsedLimit, err := strconv.Atoi(limitStr); err == nil && parsedLimit > 0 {
			limit = parsedLimit
		}
	}

	if limit > MaxLimit {
		limit = MaxLimit
	}

	return Params{
		Page:  page,
		Limit: limit,
	}
}

func NewMeta(params Params, totalItems int) Meta {
	if params.Page < 1 {
		params.Page = DefaultPage
	}

	if params.Limit < 1 {
		params.Limit = DefaultLimit
	}

	totalPages := 0
	if totalItems > 0 {
		totalPages = (totalItems + params.Limit - 1) / params.Limit
	}

	hasNextPage := params.Page < totalPages

	return Meta{
		Page:        params.Page,
		Limit:       params.Limit,
		TotalItems:  totalItems,
		TotalPages:  totalPages,
		HasNextPage: hasNextPage,
	}
}

func NewPageResult[T any](items []T, meta Meta) PageResult[T] {
	if items == nil {
		items = []T{}
	}

	return PageResult[T]{
		Items:      items,
		Pagination: meta,
	}
}
