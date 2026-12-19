package actions

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/support/catalog"
)

var (
	ErrRepositoryNotFound = errors.New("the repository doesn't exist or isn't public")
	ErrNotLaravelPackage  = errors.New("the repository's go.mod or Cargo.toml doesn't depend on Laravel Go or Laravel Rust")
	ErrCrateNotPublished  = errors.New("the crate isn't published on crates.io yet")
)

type githubRepository struct {
	FullName      string     `json:"full_name"`
	DefaultBranch string     `json:"default_branch"`
	Description   *string    `json:"description"`
	Homepage      *string    `json:"homepage"`
	Stars         int64      `json:"stargazers_count"`
	Archived      bool       `json:"archived"`
	PushedAt      *time.Time `json:"pushed_at"`
	OpenIssues    int64      `json:"open_issues_count"`
	Fork          bool       `json:"fork"`
	Topics        []string   `json:"topics"`
	License       *struct {
		SPDXID string `json:"spdx_id"`
	} `json:"license"`
}

type release struct {
	Version string
	At      *time.Time
}

// ImportRepository reads a GitHub repository, checks that it's a Laravel Go
// or Laravel Rust package (or a repository of agent skills for one), and
// lists it, or refreshes its listing.
func ImportRepository(ctx context.Context, repo catalog.Repository, source models.Source) (models.Package, error) {
	return importRepository(ctx, repo, source, "")
}

// ImportCrateRepository lists a crate found on crates.io from its GitHub
// repository. crates.io has already confirmed the crate depends on Laravel
// Rust, so a repository whose root Cargo.toml is a workspace, with the
// crate in a subfolder, is still listed under the crate's name.
func ImportCrateRepository(ctx context.Context, repo catalog.Repository, crate string) (models.Package, error) {
	return importRepository(ctx, repo, models.FoundOnCrates, crate)
}

func importRepository(ctx context.Context, repo catalog.Repository, source models.Source, crate string) (models.Package, error) {
	if catalog.IsFrameworkRepository(repo) {
		return models.Package{}, ErrNotLaravelPackage
	}

	info, err := fetchRepository(ctx, repo)
	if err != nil {
		return models.Package{}, err
	}

	files := listFiles(ctx, repo, info.DefaultBranch)
	skills := fetchSkills(ctx, files)
	kind := models.PackageKind

	manifest, manifestText, err := fetchManifest(ctx, files)
	if errors.Is(err, ErrNotLaravelPackage) && crate != "" {
		manifest, err = catalog.Manifest{Language: catalog.Rust, Module: crate}, nil
	}
	if errors.Is(err, ErrNotLaravelPackage) {
		language, ok := catalog.SkillLanguage(skills...)
		if !ok {
			return models.Package{}, err
		}
		manifest = catalog.Manifest{Language: language, Module: "github.com/" + repo.FullName()}
		kind = models.SkillKind
		err = nil
	}
	if err != nil {
		return models.Package{}, err
	}

	var latest release
	if kind == models.SkillKind {
		latest = fetchGitHubRelease(ctx, repo)
	} else if latest, err = fetchRelease(ctx, manifest); err != nil {
		return models.Package{}, err
	}

	readme := fetchReadme(ctx, files)
	description := info.Description
	if description != nil && strings.TrimSpace(*description) == "" {
		description = nil
	}

	values := db.Values{
		"kind":           kind,
		"repo_owner":     repo.Owner,
		"repo_name":      repo.Name,
		"description":    description,
		"homepage":       blankToNil(info.Homepage),
		"license":        licenseOf(info),
		"stars":          info.Stars,
		"latest_version": nilIfEmpty(latest.Version),
		"released_at":    latest.At,
		"archived":       info.Archived,
		"pushed_at":      info.PushedAt,
		"open_issues":    info.OpenIssues,
		"synced_at":      date.Now(ctx),
	}

	// A PHP origin or category set by hand stays unless the repository now
	// names an origin itself...
	if portedFrom := catalog.DetectPortedFrom(repo, deref(info.Description), manifestText, readme); portedFrom != "" {
		values["ported_from"] = portedFrom
	}

	// ferry.json is the author's own declaration, so it wins over what the
	// README suggests...
	declaration, alsoPorts, err := fetchDeclaration(ctx, files)
	if err != nil {
		return models.Package{}, err
	}
	for key, value := range declaration {
		values[key] = value
	}

	existing, err := model.Query[models.Package]().
		WhereEq("language", manifest.Language).
		WhereEq("module", manifest.Module).
		First(ctx)
	// Categorize on every import, so a better description, new topics or an
	// improved categorizer moves the package to the right place.
	values["category_id"] = categoryID(ctx, repo.Name, deref(info.Description), info.Topics)

	if err == nil {
		if kind == models.PackageKind && existing.PortedFrom == nil {
			inferPortedFrom(ctx, repo, values)
		}
		if err := model.Update(ctx, &existing, values); err != nil {
			return models.Package{}, fmt.Errorf("updating %s: %w", manifest.Module, err)
		}

		return finishImport(ctx, existing, skills, alsoPorts)
	}
	if !db.IsNotFound(err) {
		return models.Package{}, err
	}

	if kind == models.PackageKind {
		inferPortedFrom(ctx, repo, values)
	}
	values["language"] = manifest.Language
	values["module"] = manifest.Module
	values["source"] = source

	pkg, _, err := model.UpdateOrCreate[models.Package](ctx,
		db.Values{"language": manifest.Language, "repo_owner": repo.Owner, "repo_name": repo.Name},
		values,
	)
	if err != nil {
		return models.Package{}, fmt.Errorf("listing %s: %w", manifest.Module, err)
	}

	return finishImport(ctx, pkg, skills, alsoPorts)
}

func finishImport(ctx context.Context, pkg models.Package, skills []catalog.Skill, alsoPorts []string) (models.Package, error) {
	if err := syncSkills(ctx, pkg.ID, skills); err != nil {
		return pkg, err
	}
	if err := syncAlsoPorts(ctx, pkg, alsoPorts); err != nil {
		return pkg, err
	}
	if err := RefreshLineage(ctx, &pkg); err != nil {
		return pkg, err
	}

	return pkg, nil
}

// fetchDeclaration reads ferry.json: the columns it sets, and the PHP
// packages its ports list names after the main one. A missing file clears
// any earlier declaration, those included; a malformed one is recorded so
// the package page can say why it isn't shown.
func fetchDeclaration(ctx context.Context, files *repoFiles) (db.Values, []string, error) {
	cleared := db.Values{"parity": nil, "missing_features": nil, "manifest_error": nil}

	contents, ok, err := files.read(ctx, "ferry.json")
	if err != nil {
		return nil, nil, err
	}
	if !ok || strings.TrimSpace(contents) == "" {
		return cleared, nil, nil
	}

	manifest, parseErr := catalog.ParseFerryManifest(contents)
	if parseErr != nil {
		cleared["manifest_error"] = parseErr.Error()
		return cleared, nil, nil
	}

	values := db.Values{
		"parity":           nilIfEmpty(manifest.Parity),
		"missing_features": nilIfEmpty(strings.Join(manifest.Missing, "\n")),
		"manifest_error":   nil,
	}
	if manifest.Ports != "" {
		values["ported_from"] = manifest.Ports
	}

	return values, manifest.AlsoPorts, nil
}

// syncAlsoPorts records the PHP packages a port's ferry.json lists after its
// main one, and forgets the ones it no longer lists. Each PHP original is read from
// Packagist when Ferry doesn't have it yet, so its page exists and the
// official check can use its GitHub owner. Packagist being unavailable
// never fails an import: the vendor check still applies.
func syncAlsoPorts(ctx context.Context, pkg models.Package, names []string) error {
	rows := make([]models.AlsoPort, 0, len(names))
	for _, name := range names {
		phpOwner := ""
		if php, err := EnsurePhpPackage(ctx, name, PhpPackageMaxAge); err == nil {
			phpOwner = php.Owner()
		}
		rows = append(rows, models.AlsoPort{
			PackageID:  pkg.ID,
			PhpPackage: name,
			Official:   catalog.IsOfficialPort(name, phpOwner, pkg.RepoOwner),
		})
	}

	if len(rows) > 0 {
		if _, err := model.Upsert(ctx, rows, []string{"package_id", "php_package"}, "official"); err != nil {
			return fmt.Errorf("saving also_ports: %w", err)
		}
	}

	stale := model.Query[models.AlsoPort]().WhereEq("package_id", pkg.ID)
	if len(names) > 0 {
		stale = stale.WhereNotIn("php_package", names)
	}
	if _, err := stale.Delete(ctx); err != nil {
		return fmt.Errorf("removing old also_ports: %w", err)
	}

	return nil
}

func fetchRepository(ctx context.Context, repo catalog.Repository) (githubRepository, error) {
	res, err := services.From(ctx).GitHub.AcceptJSON().Get(ctx, "/repos/"+repo.FullName())
	if err != nil {
		return githubRepository{}, err
	}
	if res.Status == http.StatusNotFound {
		return githubRepository{}, ErrRepositoryNotFound
	}
	if err := res.EnsureSuccessful(); err != nil {
		return githubRepository{}, fmt.Errorf("reading %s on GitHub: %w", repo.FullName(), err)
	}

	info, err := res.JSON[githubRepository]()
	if err != nil {
		return githubRepository{}, err
	}
	if info.Fork {
		return githubRepository{}, fmt.Errorf("%s is a fork: submit the original repository", repo.FullName())
	}

	return info, nil
}

// fetchSkills reads every SKILL.md in the repository. Skills are a bonus on
// a package, so a failure to read them never stops an import...
func fetchSkills(ctx context.Context, files *repoFiles) []catalog.Skill {
	var skills []catalog.Skill
	for _, path := range files.skillPaths() {
		contents, ok, err := files.read(ctx, path)
		if err != nil || !ok {
			continue
		}
		if skill, ok := catalog.ParseSkill(path, contents); ok {
			skills = append(skills, skill)
		}
	}

	return skills
}

func syncSkills(ctx context.Context, packageID int64, skills []catalog.Skill) error {
	paths := make([]string, 0, len(skills))
	rows := make([]models.Skill, 0, len(skills))
	for _, skill := range skills {
		paths = append(paths, skill.Path)
		rows = append(rows, models.Skill{
			PackageID:   packageID,
			Name:        truncate(skill.Name, 200),
			Description: nilIfEmpty(truncate(skill.Description, 1000)),
			Path:        skill.Path,
		})
	}

	if len(rows) > 0 {
		if _, err := model.Upsert(ctx, rows, []string{"package_id", "path"}, "name", "description"); err != nil {
			return fmt.Errorf("saving skills: %w", err)
		}
	}

	stale := model.Query[models.Skill]().WhereEq("package_id", packageID)
	if len(paths) > 0 {
		stale = stale.WhereNotIn("path", paths)
	}
	if _, err := stale.Delete(ctx); err != nil {
		return fmt.Errorf("removing old skills: %w", err)
	}

	return nil
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}

	return s
}

func fetchGitHubRelease(ctx context.Context, repo catalog.Repository) release {
	type latest struct {
		TagName     string    `json:"tag_name"`
		PublishedAt time.Time `json:"published_at"`
	}

	res, err := services.From(ctx).GitHub.AcceptJSON().Get(ctx, "/repos/"+repo.FullName()+"/releases/latest")
	if err != nil || !res.Successful() {
		return release{}
	}

	found, err := res.JSON[latest]()
	if err != nil || found.TagName == "" {
		return release{}
	}

	return release{Version: found.TagName, At: &found.PublishedAt}
}

// fetchManifest finds the go.mod or Cargo.toml that makes a repository a
// Laravel Go or Laravel Rust package. It also returns the file's text: a
// Cargo.toml description such as "Rust port of laravel/passkeys" names the
// PHP package as surely as a README does.
func fetchManifest(ctx context.Context, files *repoFiles) (catalog.Manifest, string, error) {
	// Some repositories keep the Go module in go/ alongside other languages.
	// Only use it when the tree confirms there is no root manifest.
	goMod := "go.mod"
	if !files.has(goMod) && !files.has("Cargo.toml") {
		goMod = "go/go.mod"
	}
	if contents, ok, err := files.read(ctx, goMod); err != nil {
		return catalog.Manifest{}, "", err
	} else if ok {
		if manifest, found := catalog.ParseGoMod(contents); found {
			return manifest, contents, nil
		}
	}

	if contents, ok, err := files.read(ctx, "Cargo.toml"); err != nil {
		return catalog.Manifest{}, "", err
	} else if ok {
		if manifest, found := catalog.ParseCargoToml(contents); found {
			return manifest, contents, nil
		}
	}

	return catalog.Manifest{}, "", ErrNotLaravelPackage
}

// The README only feeds the "ported from" check, so a failure to read it
// never stops an import.
func fetchReadme(ctx context.Context, files *repoFiles) string {
	name := files.readme()
	if name == "" {
		return ""
	}
	text, ok, err := files.read(ctx, name)
	if err != nil || !ok {
		return ""
	}
	if len(text) > 20_000 {
		text = text[:20_000]
	}

	return text
}

func fetchRelease(ctx context.Context, manifest catalog.Manifest) (release, error) {
	if manifest.Language == catalog.Rust {
		return fetchCrateRelease(ctx, manifest.Module)
	}

	return fetchModuleRelease(ctx, manifest.Module), nil
}

func fetchModuleRelease(ctx context.Context, module string) release {
	type latest struct {
		Version string    `json:"Version"`
		Time    time.Time `json:"Time"`
	}

	res, err := services.From(ctx).GoProxy.Get(ctx, "/"+catalog.EscapeModulePath(module)+"/@latest")
	if err != nil || !res.Successful() {
		return release{}
	}

	found, err := res.JSON[latest]()
	if err != nil || found.Version == "" {
		return release{}
	}

	return release{Version: found.Version, At: &found.Time}
}

func fetchCrateRelease(ctx context.Context, crate string) (release, error) {
	type crateResponse struct {
		Crate struct {
			MaxStableVersion *string   `json:"max_stable_version"`
			MaxVersion       string    `json:"max_version"`
			UpdatedAt        time.Time `json:"updated_at"`
		} `json:"crate"`
	}

	res, err := services.From(ctx).Crates.Get(ctx, "/crates/"+crate)
	if err != nil {
		return release{}, err
	}
	if res.Status == http.StatusNotFound {
		return release{}, ErrCrateNotPublished
	}
	if err := res.EnsureSuccessful(); err != nil {
		return release{}, fmt.Errorf("reading %s on crates.io: %w", crate, err)
	}

	found, err := res.JSON[crateResponse]()
	if err != nil {
		return release{}, err
	}

	version := found.Crate.MaxVersion
	if found.Crate.MaxStableVersion != nil && *found.Crate.MaxStableVersion != "" {
		version = *found.Crate.MaxStableVersion
	}

	return release{Version: version, At: &found.Crate.UpdatedAt}, nil
}

// Recategorize sorts every package again from what Ferry already stores:
// its name, description and skills. It makes no network calls, and reports
// how many packages moved.
func Recategorize(ctx context.Context) (int, error) {
	categories, err := model.Query[models.Category]().Get(ctx)
	if err != nil {
		return 0, err
	}
	ids := map[string]int64{}
	for _, c := range categories {
		ids[c.Slug] = c.ID
	}

	packages, err := model.Query[models.Package]().With("skills").Get(ctx)
	if err != nil {
		return 0, err
	}

	moved := 0
	for i := range packages {
		pkg := &packages[i]
		text := deref(pkg.Description)
		for _, skill := range pkg.Skills {
			text += " " + deref(skill.Description)
		}

		id, ok := ids[catalog.Categorize(pkg.RepoName, text, nil).Slug]
		if !ok || (pkg.CategoryID != nil && *pkg.CategoryID == id) {
			continue
		}
		if err := model.Update(ctx, pkg, db.Values{"category_id": id}); err != nil {
			return moved, err
		}
		moved++
	}

	return moved, nil
}

func categoryID(ctx context.Context, name, description string, topics []string) *int64 {
	slug := catalog.Categorize(name, description, topics).Slug

	id, err := model.Query[models.Category]().WhereEq("slug", slug).Value[int64](ctx, "id")
	if err != nil {
		return nil
	}

	return &id
}

func licenseOf(info githubRepository) *string {
	if info.License == nil || info.License.SPDXID == "" || info.License.SPDXID == "NOASSERTION" {
		return nil
	}

	return &info.License.SPDXID
}

func blankToNil(s *string) *string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}

	return s
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}

// inferPortedFrom links a package to the PHP package its name comes from,
// when the repository's README and ferry.json name none: spatie's
// laravel-permission-go is a port of spatie/laravel-permission when
// Packagist lists that package. It never replaces an origin already found.
func inferPortedFrom(ctx context.Context, repo catalog.Repository, values db.Values) {
	if _, ok := values["ported_from"]; ok {
		return
	}
	if php := FindPortOrigin(ctx, repo); php != "" {
		values["ported_from"] = php
	}
}

// FindPortOrigin returns the PHP package a repository's name says it ports,
// or "" when Packagist lists none of the candidates.
func FindPortOrigin(ctx context.Context, repo catalog.Repository) string {
	for _, candidate := range catalog.PortCandidates(repo) {
		if _, err := EnsurePhpPackage(ctx, candidate, PhpPackageMaxAge); err == nil {
			return candidate
		}
	}

	return ""
}

// LinkPorts links every listed package that has no PHP origin yet to the
// one its name points to, and marks the official ones. It reads Packagist
// only, never GitHub, and reports how many packages it linked.
func LinkPorts(ctx context.Context) (int, error) {
	packages, err := model.Query[models.Package]().
		WhereNull("ported_from").
		WhereEq("kind", models.PackageKind).
		Get(ctx)
	if err != nil {
		return 0, err
	}

	linked := 0
	for i := range packages {
		pkg := &packages[i]
		php := FindPortOrigin(ctx, pkg.Repository())
		if php == "" {
			continue
		}
		if err := model.Update(ctx, pkg, db.Values{"ported_from": php}); err != nil {
			return linked, err
		}
		if err := RefreshLineage(ctx, pkg); err != nil {
			return linked, err
		}
		linked++
	}

	return linked, nil
}
