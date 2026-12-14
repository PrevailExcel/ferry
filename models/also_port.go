package models

import "time"

// AlsoPort is a PHP package a port's ferry.json lists after its main one in
// "ports". Official is worked out for this PHP package, so it can differ
// from the port's own Official.
type AlsoPort struct {
	ID         int64     `json:"id"`
	PackageID  int64     `json:"package_id"`
	PhpPackage string    `json:"php_package"`
	Official   bool      `json:"official"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}
