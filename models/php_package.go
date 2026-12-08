package models

import (
	"time"

	"app/support/catalog"
)

// PhpPackage is a Composer package from Packagist: the original that Go and
// Rust packages port.
type PhpPackage struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Description *string    `json:"description"`
	Repository  *string    `json:"repository"`
	RepoOwner   *string    `json:"repo_owner"`
	Downloads   int64      `json:"downloads" db:",default"`
	Favers      int64      `json:"favers" db:",default"`
	Abandoned   bool       `json:"abandoned" db:",default"`
	Replacement *string    `json:"replacement"`
	SyncedAt    *time.Time `json:"synced_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (p PhpPackage) Vendor() string {
	return catalog.ComposerVendor(p.Name)
}

func (p PhpPackage) Path() string {
	return "/php/" + p.Name
}

func (p PhpPackage) PackagistURL() string {
	return "https://packagist.org/packages/" + p.Name
}

// LaraPluginsURL links to the package's health report on LaraPlugins.io.
func (p PhpPackage) LaraPluginsURL() string {
	return "https://laraplugins.io/plugins/" + p.Name
}

func (p PhpPackage) Summary() string {
	if p.Description == nil {
		return ""
	}

	return *p.Description
}

func (p PhpPackage) Owner() string {
	if p.RepoOwner == nil {
		return ""
	}

	return *p.RepoOwner
}
