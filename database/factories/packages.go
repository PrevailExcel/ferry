package factories

import (
	"go.laravel.com/factory"

	"app/models"
	"app/support/catalog"
)

var Category = factory.New(func(fake *factory.Faker) models.Category {
	slug := fake.Unique().Slug()

	return models.Category{Slug: slug, Name: fake.Words(2)}
})

var Package = factory.New(func(fake *factory.Faker) models.Package {
	owner := fake.Unique().Slug()
	name := "laravel-go-" + fake.Unique().Slug()

	return models.Package{
		Language:      catalog.Go,
		Module:        "github.com/" + owner + "/" + name,
		RepoOwner:     owner,
		RepoName:      name,
		Description:   new(fake.Sentence()),
		LatestVersion: new("v0.1.0"),
		Source:        models.Submitted,
	}
})

func Rust(fake *factory.Faker, pkg *models.Package) {
	pkg.Language = catalog.Rust
	pkg.Module = pkg.RepoName
}

func SkillRepository(_ *factory.Faker, pkg *models.Package) {
	pkg.Kind = models.SkillKind
	pkg.Module = "github.com/" + pkg.RepoOwner + "/" + pkg.RepoName
	pkg.LatestVersion = nil
}

func HiddenPackage(_ *factory.Faker, pkg *models.Package) {
	pkg.Status = models.Hidden
}

func PortOf(php string) func(*factory.Faker, *models.Package) {
	return func(_ *factory.Faker, pkg *models.Package) {
		pkg.PortedFrom = &php
	}
}
