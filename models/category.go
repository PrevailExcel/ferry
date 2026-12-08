package models

import "time"

type Category struct {
	ID        int64     `json:"id"`
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	Position  int64     `json:"position" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Packages      []Package `json:"packages,omitzero" model:"has_many"`
	PackagesCount int       `json:"packages_count" model:"count"`
}

type PortRequest struct {
	ID         int64     `json:"id"`
	PhpPackage string    `json:"php_package"`
	Votes      int64     `json:"votes" db:",default"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}
