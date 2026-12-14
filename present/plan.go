package present

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"app/actions"
	"app/support/catalog"
)

// Plan maps a PHP app's Composer dependencies to Laravel Go and Laravel Rust.
type Plan struct {
	Target   string      `json:"target"`
	Summary  PlanSummary `json:"summary"`
	Packages []PlanEntry `json:"packages"`
	Skipped  []string    `json:"skipped"`
}

type PlanSummary struct {
	Total     int           `json:"total"`
	Framework int           `json:"framework"`
	Go        *LangCoverage `json:"go,omitempty"`
	Rust      *LangCoverage `json:"rust,omitempty"`
}

// LangCoverage is how much of the app one language covers.
type LangCoverage struct {
	Ported   int      `json:"ported"`
	Official int      `json:"official"`
	Complete int      `json:"complete"`
	BuiltIn  int      `json:"built_in"`
	Instead  int      `json:"instead"`
	Missing  []string `json:"missing"`
}

// Covered is how many packages need no new code: ported, built into the
// framework, or with a package Ferry recommends instead.
func (c LangCoverage) Covered() int {
	return c.Ported + c.BuiltIn + c.Instead
}

// Community is how many of the recommended ports aren't official.
func (c LangCoverage) Community() int {
	return c.Ported - c.Official
}

// Movable is how many packages a migration has to deal with, leaving out the
// framework itself.
func (s PlanSummary) Movable() int {
	return s.Total - s.Framework
}

type PlanEntry struct {
	PhpPackage string  `json:"php_package"`
	URL        string  `json:"url"`
	Status     string  `json:"status"`
	Note       string  `json:"note,omitempty"`
	Go         *Choice `json:"go,omitempty"`
	Rust       *Choice `json:"rust,omitempty"`
	Requests   int64   `json:"port_requests"`
}

// Choice is the port Ferry recommends in one language and the others, the
// framework feature that makes a port unnecessary, or a package to use
// instead (see Instead for its advice).
type Choice struct {
	BuiltIn      *catalog.BuiltIn `json:"built_in"`
	Recommended  *Package         `json:"recommended"`
	Alternatives []Package        `json:"alternatives"`
	Instead      *Instead         `json:"instead"`
}

// Packages that are the framework itself, rather than something to port.
var frameworkPackages = map[string]string{
	"laravel/framework": "Part of the framework: use Laravel Go or Laravel Rust itself.",
	"laravel/laravel":   "The application skeleton: start from the Laravel Go or Laravel Rust skeleton.",
	"laravel/tinker":    "A PHP REPL with no direct equivalent.",
}

func NewPlan(resolved []actions.Ports, skipped []string, target, base string) Plan {
	plan := Plan{Target: target, Packages: make([]PlanEntry, 0, len(resolved)), Skipped: skipped}
	if plan.Skipped == nil {
		plan.Skipped = []string{}
	}
	wantGo, wantRust := target != "rust", target != "go"
	if wantGo {
		plan.Summary.Go = &LangCoverage{Missing: []string{}}
	}
	if wantRust {
		plan.Summary.Rust = &LangCoverage{Missing: []string{}}
	}

	for _, ports := range resolved {
		doc := NewPorts(ports, base)
		entry := PlanEntry{PhpPackage: doc.PhpPackage, URL: doc.URL, Status: doc.Status, Requests: doc.Requests}
		plan.Summary.Total++

		if note, ok := frameworkPackages[doc.PhpPackage]; ok {
			entry.Status, entry.Note = "framework", note
			plan.Summary.Framework++
			plan.Packages = append(plan.Packages, entry)
			continue
		}
		if doc.Original != nil && doc.Original.Abandoned {
			entry.Note = "Abandoned on Packagist."
			if doc.Original.Replacement != nil {
				entry.Note = "Abandoned on Packagist in favour of " + *doc.Original.Replacement + "."
			}
		}

		if wantGo {
			entry.Go = choose(doc.Go)
			entry.Go.BuiltIn = doc.BuiltIn.Go
			entry.Go.Instead = doc.Instead.Go
			cover(plan.Summary.Go, entry.Go, doc.PhpPackage)
		}
		if wantRust {
			entry.Rust = choose(doc.Rust)
			entry.Rust.BuiltIn = doc.BuiltIn.Rust
			entry.Rust.Instead = doc.Instead.Rust
			cover(plan.Summary.Rust, entry.Rust, doc.PhpPackage)
		}
		plan.Packages = append(plan.Packages, entry)
	}

	return plan
}

func cover(c *LangCoverage, choice *Choice, php string) {
	if choice.BuiltIn != nil {
		c.BuiltIn++
		return
	}
	if choice.Recommended == nil && choice.Instead != nil {
		c.Instead++
		return
	}
	if choice.Recommended == nil {
		c.Missing = append(c.Missing, php)
		return
	}
	c.Ported++
	if choice.Recommended.Official {
		c.Official++
	}
	if choice.Recommended.Parity != nil && choice.Recommended.Parity.Level == "complete" {
		c.Complete++
	}
}

// choose recommends a port: maintained before stale or archived, official
// before community, a port whose main package this is before one that ports
// it as an extra, declared-complete before partial, then by stars.
func choose(ports []Package) *Choice {
	choice := &Choice{Alternatives: []Package{}}
	if len(ports) == 0 {
		return choice
	}

	ranked := slices.Clone(ports)
	slices.SortStableFunc(ranked, func(a, b Package) int {
		return cmp.Or(
			cmp.Compare(maintenanceRank(a), maintenanceRank(b)),
			cmp.Compare(boolRank(b.Official), boolRank(a.Official)),
			cmp.Compare(boolRank(a.IsCovering()), boolRank(b.IsCovering())),
			cmp.Compare(parityRank(a), parityRank(b)),
			cmp.Compare(b.Stars, a.Stars),
		)
	})
	choice.Recommended = &ranked[0]
	choice.Alternatives = append(choice.Alternatives, ranked[1:]...)

	return choice
}

func maintenanceRank(p Package) int {
	switch p.Maintenance.Status {
	case "active", "quiet":
		return 0
	case "unknown":
		return 1
	case "stale":
		return 2
	default:
		return 3
	}
}

func parityRank(p Package) int {
	if p.Parity == nil {
		return 2
	}
	switch p.Parity.Level {
	case "complete":
		return 0
	case "partial":
		return 1
	case "early":
		return 3
	default:
		return 2
	}
}

func boolRank(b bool) int {
	if b {
		return 1
	}

	return 0
}

// PlanMarkdown is the plan as a checklist an agent can act on.
func PlanMarkdown(plan Plan) string {
	var b strings.Builder

	b.WriteString("# Migration plan\n\n")
	for _, lang := range []struct {
		name string
		c    *LangCoverage
	}{{"Laravel Go", plan.Summary.Go}, {"Laravel Rust", plan.Summary.Rust}} {
		if lang.c == nil {
			continue
		}
		fmt.Fprintf(&b, "- %s: %d of %d packages have a port (%d official, %d declared complete).", lang.name, lang.c.Ported, plan.Summary.Movable(), lang.c.Official, lang.c.Complete)
		if lang.c.BuiltIn > 0 {
			fmt.Fprintf(&b, " %d more are built into the framework.", lang.c.BuiltIn)
		}
		if lang.c.Instead > 0 {
			fmt.Fprintf(&b, " %d more are better replaced by another package.", lang.c.Instead)
		}
		b.WriteString("\n")
	}
	if plan.Summary.Framework > 0 {
		fmt.Fprintf(&b, "- %d belong to the framework itself.\n", plan.Summary.Framework)
	}
	b.WriteString("\n")

	for _, e := range plan.Packages {
		fmt.Fprintf(&b, "## %s\n\n", e.PhpPackage)
		if e.Note != "" {
			fmt.Fprintf(&b, "%s\n\n", e.Note)
		}
		if e.Status == "framework" {
			continue
		}
		writeChoice(&b, "Laravel Go", e.Go)
		writeChoice(&b, "Laravel Rust", e.Rust)
		b.WriteString("\n")
	}

	if len(plan.Skipped) > 0 {
		fmt.Fprintf(&b, "Skipped (platform requirements or not Composer names): %s\n\n", strings.Join(plan.Skipped, ", "))
	}
	b.WriteString("For anything not ported, write the integration yourself or call request_port so authors know it's wanted.\n")

	return b.String()
}

func writeChoice(b *strings.Builder, framework string, c *Choice) {
	if c == nil {
		return
	}
	if c.BuiltIn != nil {
		fmt.Fprintf(b, "- %s: built in, no port needed. %s.\n", framework, builtInLine(*c.BuiltIn))
		return
	}
	if c.Recommended == nil && c.Instead != nil {
		fmt.Fprintf(b, "- %s: use %s/%s instead. %s Install: `%s`\n", framework, c.Instead.Package.Owner, c.Instead.Package.Name, c.Instead.Reason, c.Instead.Package.Install)
		return
	}
	if c.Recommended == nil {
		fmt.Fprintf(b, "- %s: no port yet.\n", framework)
		return
	}
	p := c.Recommended
	fmt.Fprintf(b, "- %s: use %s/%s (%s; %s", framework, p.Owner, p.Name, originShort(*p), strings.ToLower(p.Maintenance.Label))
	if p.covering != "" {
		fmt.Fprintf(b, "; main package %s", *p.PortedFrom)
	}
	if p.Parity != nil {
		fmt.Fprintf(b, "; %s", strings.ToLower(p.Parity.Label))
	}
	b.WriteString(")")
	if p.Install != "" {
		fmt.Fprintf(b, ". Install: `%s`", p.Install)
	}
	b.WriteString("\n")
	if p.Parity != nil {
		for _, m := range p.Parity.Missing {
			fmt.Fprintf(b, "  - Missing: %s\n", m)
		}
	}
	if len(c.Alternatives) > 0 {
		names := make([]string, 0, len(c.Alternatives))
		for _, a := range c.Alternatives {
			names = append(names, a.Owner+"/"+a.Name)
		}
		fmt.Fprintf(b, "  - Alternatives: %s\n", strings.Join(names, ", "))
	}
	if c.Instead != nil {
		fmt.Fprintf(b, "  - Also consider %s/%s. %s\n", c.Instead.Package.Owner, c.Instead.Package.Name, c.Instead.Reason)
	}
}

func originShort(p Package) string {
	if p.Origin == "official_port" {
		return "official"
	}

	return "community"
}
