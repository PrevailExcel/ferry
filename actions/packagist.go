package actions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/support/catalog"
)

// ErrPhpPackageNotFound means Packagist doesn't know the Composer name.
var ErrPhpPackageNotFound = errors.New("Packagist doesn't list that package")

// PhpPackageMaxAge is how long Ferry trusts what it last read from Packagist.
const PhpPackageMaxAge = 24 * time.Hour

// EnsurePhpPackage returns the PHP package, reading it from Packagist when
// Ferry doesn't have it or its copy is older than maxAge. When Packagist
// can't be reached, a stale copy is better than none.
func EnsurePhpPackage(ctx context.Context, name string, maxAge time.Duration) (models.PhpPackage, error) {
	existing, err := model.Query[models.PhpPackage]().WhereEq("name", name).First(ctx)
	found := err == nil
	if err != nil && !db.IsNotFound(err) {
		return models.PhpPackage{}, err
	}
	if found && existing.SyncedAt != nil && date.Now(ctx).Sub(*existing.SyncedAt) < maxAge {
		return existing, nil
	}

	values, err := fetchPhpPackage(ctx, name)
	if err != nil {
		if found && !errors.Is(err, ErrPhpPackageNotFound) {
			return existing, nil
		}

		return models.PhpPackage{}, err
	}

	pkg, _, err := model.UpdateOrCreate[models.PhpPackage](ctx, db.Values{"name": name}, values)

	return pkg, err
}

func fetchPhpPackage(ctx context.Context, name string) (db.Values, error) {
	type response struct {
		Package struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			Repository  string          `json:"repository"`
			Favers      int64           `json:"favers"`
			Abandoned   json.RawMessage `json:"abandoned"`
			Downloads   struct {
				Total int64 `json:"total"`
			} `json:"downloads"`
		} `json:"package"`
	}

	res, err := services.From(ctx).Packagist.Get(ctx, "/packages/"+name+".json")
	if err != nil {
		return nil, err
	}
	if res.Status == http.StatusNotFound {
		return nil, ErrPhpPackageNotFound
	}
	if err := res.EnsureSuccessful(); err != nil {
		return nil, fmt.Errorf("reading %s on Packagist: %w", name, err)
	}

	found, err := res.JSON[response]()
	if err != nil {
		return nil, err
	}

	abandoned, replacement := parseAbandoned(found.Package.Abandoned)

	var owner *string
	if repo, ok := catalog.ParseGitHubURL(found.Package.Repository); ok {
		owner = &repo.Owner
	}

	return db.Values{
		"description": nilIfEmpty(truncate(found.Package.Description, 1000)),
		"repository":  nilIfEmpty(found.Package.Repository),
		"repo_owner":  owner,
		"downloads":   found.Package.Downloads.Total,
		"favers":      found.Package.Favers,
		"abandoned":   abandoned,
		"replacement": replacement,
		"synced_at":   date.Now(ctx),
	}, nil
}

// Packagist reports abandoned as false, true, or the name of the package
// that replaces it.
func parseAbandoned(raw json.RawMessage) (bool, *string) {
	var flag bool
	if json.Unmarshal(raw, &flag) == nil {
		return flag, nil
	}

	var replacement string
	if json.Unmarshal(raw, &replacement) == nil && replacement != "" {
		return true, &replacement
	}

	return false, nil
}

// RefreshLineage makes sure a port's PHP original is known and marks the
// port official when it comes from the same people. Packagist being
// unavailable never fails an import: the vendor check still applies.
func RefreshLineage(ctx context.Context, pkg *models.Package) error {
	if pkg.PortedFrom == nil {
		if pkg.Official {
			pkg.Official = false
			return model.Update(ctx, pkg, db.Values{"official": false})
		}

		return nil
	}

	phpOwner := ""
	if php, err := EnsurePhpPackage(ctx, *pkg.PortedFrom, PhpPackageMaxAge); err == nil {
		phpOwner = php.Owner()
	}

	official := catalog.IsOfficialPort(*pkg.PortedFrom, phpOwner, pkg.RepoOwner)
	if official == pkg.Official {
		return nil
	}
	if err := model.Update(ctx, pkg, db.Values{"official": official}); err != nil {
		return err
	}
	pkg.Official = official

	return nil
}
