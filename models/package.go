package models

import (
	"strings"
	"time"

	"go.laravel.com/model"

	"app/support/catalog"
)

type Status string

const (
	Listed Status = "listed"
	Hidden Status = "hidden"
)

type Source string

const (
	Submitted     Source = "submitted"
	FoundOnCrates Source = "crates"
	FoundOnGitHub Source = "github"
)

type Kind string

const (
	// PackageKind is a Go module or Rust crate that depends on the framework.
	PackageKind Kind = "package"
	// SkillKind is a repository of agent skills for Laravel Go or Laravel Rust.
	SkillKind Kind = "skill"
)

type Package struct {
	ID              int64            `json:"id"`
	Kind            Kind             `json:"kind" db:",default"`
	Language        catalog.Language `json:"language"`
	Module          string           `json:"module"`
	RepoOwner       string           `json:"repo_owner"`
	RepoName        string           `json:"repo_name"`
	Description     *string          `json:"description"`
	Homepage        *string          `json:"homepage"`
	License         *string          `json:"license"`
	Stars           int64            `json:"stars" db:",default"`
	LatestVersion   *string          `json:"latest_version"`
	ReleasedAt      *time.Time       `json:"released_at"`
	PortedFrom      *string          `json:"ported_from"`
	CategoryID      *int64           `json:"category_id"`
	Source          Source           `json:"source"`
	Status          Status           `json:"status" db:",default"`
	Archived        bool             `json:"archived" db:",default"`
	Official        bool             `json:"official" db:",default"`
	Parity          *string          `json:"parity"`
	MissingFeatures *string          `json:"missing_features"`
	ManifestError   *string          `json:"manifest_error"`
	PushedAt        *time.Time       `json:"pushed_at"`
	OpenIssues      int64            `json:"open_issues" db:",default"`
	SyncedAt        *time.Time       `json:"synced_at"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`

	Category    *Category `json:"category,omitzero" model:"belongs_to"`
	Skills      []Skill   `json:"skills,omitzero" model:"has_many"`
	SkillsCount int       `json:"skills_count" model:"count"`
}

// Skill is an agent skill found in a listed repository.
type Skill struct {
	ID          int64     `json:"id"`
	PackageID   int64     `json:"package_id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	Path        string    `json:"path"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (s Skill) Summary() string {
	if s.Description == nil {
		return ""
	}

	return *s.Description
}

func (s Skill) catalogSkill() catalog.Skill {
	return catalog.Skill{Name: s.Name, Path: s.Path}
}

func ListedPackages(q *model.Builder[Package]) *model.Builder[Package] {
	return q.WhereEq("status", Listed)
}

func (p Package) Repository() catalog.Repository {
	return catalog.Repository{Owner: p.RepoOwner, Name: p.RepoName}
}

func (p Package) RepoURL() string {
	return p.Repository().URL()
}

// Maintenance rates how actively the repository is looked after.
func (p Package) Maintenance() catalog.Maintenance {
	return catalog.AssessMaintenance(time.Now(), p.PushedAt, p.ReleasedAt, p.Archived)
}

func (p Package) ParityLevel() string {
	if p.Parity == nil {
		return ""
	}

	return *p.Parity
}

func (p Package) ParityLabel() string {
	return catalog.ParityLabel(p.ParityLevel())
}

// MissingList is the features the author says aren't ported yet.
func (p Package) MissingList() []string {
	if p.MissingFeatures == nil || *p.MissingFeatures == "" {
		return nil
	}

	return strings.Split(*p.MissingFeatures, "\n")
}

// PortKind is "Official port" or "Community port" for ports, and empty for
// packages built new.
func (p Package) PortKind() string {
	switch {
	case p.PortedFrom == nil:
		return ""
	case p.Official:
		return "Official port"
	default:
		return "Community port"
	}
}

func (p Package) PhpPath() string {
	if p.PortedFrom == nil {
		return ""
	}

	return "/php/" + *p.PortedFrom
}

// OtherBuiltIn is the feature of the other framework that does the PHP
// original's job, or nil.
func (p Package) OtherBuiltIn() *catalog.BuiltIn {
	if p.PortedFrom == nil {
		return nil
	}
	if p.IsGo() {
		return catalog.FindBuiltIn(*p.PortedFrom, catalog.Rust)
	}

	return catalog.FindBuiltIn(*p.PortedFrom, catalog.Go)
}

func (p Package) IsSkill() bool {
	return p.Kind == SkillKind
}

// IsAgentReady reports whether the repository ships agent skills. The count
// is only set on queries that load it with WithCount("skills").
func (p Package) IsAgentReady() bool {
	return p.SkillsCount > 0 || len(p.Skills) > 0
}

// InstallCommand is the line that adds the package, or for a skill
// repository, copies its first skill into .agents/skills.
func (p Package) InstallCommand() string {
	if p.IsSkill() {
		if len(p.Skills) > 0 {
			return p.SkillInstallCommand(p.Skills[0])
		}

		return ""
	}

	return catalog.InstallCommand(p.Language, p.Module)
}

func (p Package) SkillInstallCommand(skill Skill) string {
	return catalog.SkillInstallCommand(p.Repository(), skill.catalogSkill())
}

func (p Package) SkillURL(skill Skill) string {
	return p.RepoURL() + "/blob/HEAD/" + skill.Path
}

func (p Package) Path() string {
	return "/packages/" + string(p.Language) + "/" + p.RepoOwner + "/" + p.RepoName
}

func (p Package) KindName() string {
	if p.IsSkill() {
		return "Agent skill"
	}

	return "Package"
}

func (p Package) IsGo() bool {
	return p.Language == catalog.Go
}

func (p Package) LanguageName() string {
	if p.IsGo() {
		return "Laravel Go"
	}

	return "Laravel Rust"
}

func (p Package) ShortLanguage() string {
	if p.IsGo() {
		return "Go"
	}

	return "Rust"
}

func (p Package) DocsURL() string {
	if p.IsSkill() {
		return p.RepoURL()
	}
	if p.IsGo() {
		return "https://pkg.go.dev/" + p.Module
	}

	return "https://docs.rs/" + p.Module
}

func (p Package) DocsSite() string {
	if p.IsSkill() {
		return "GitHub"
	}
	if p.IsGo() {
		return "pkg.go.dev"
	}

	return "docs.rs"
}

func (p Package) RegistryURL() string {
	if p.IsSkill() {
		return p.RepoURL()
	}
	if p.IsGo() {
		return p.DocsURL()
	}

	return "https://crates.io/crates/" + p.Module
}

func (p Package) Summary() string {
	if p.Description == nil {
		return ""
	}

	return *p.Description
}
