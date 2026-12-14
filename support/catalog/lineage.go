package catalog

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

var composerName = regexp.MustCompile(`^[a-z0-9]([_.-]?[a-z0-9]+)*/[a-z0-9](([_.]|-{1,2})?[a-z0-9]+)*$`)

// NormalizeComposerName lower-cases a PHP package's Composer name, accepting
// a Packagist URL too, and reports whether it's well formed.
func NormalizeComposerName(name string) (string, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, prefix := range []string{"https://packagist.org/packages/", "http://packagist.org/packages/", "packagist.org/packages/"} {
		name = strings.TrimPrefix(name, prefix)
	}
	name = strings.TrimSuffix(strings.TrimSuffix(name, "/"), ".json")

	return name, composerName.MatchString(name)
}

// ComposerVendor is the part of a Composer name before the slash.
func ComposerVendor(name string) string {
	vendor, _, _ := strings.Cut(name, "/")

	return vendor
}

// IsOfficialPort reports whether a port comes from the people behind the PHP
// package: the port's GitHub owner is the PHP package's GitHub owner, or its
// Composer vendor.
func IsOfficialPort(phpPackage, phpRepoOwner, portOwner string) bool {
	portOwner = strings.ToLower(portOwner)
	if portOwner == "" {
		return false
	}
	if phpRepoOwner != "" && strings.EqualFold(phpRepoOwner, portOwner) {
		return true
	}

	return strings.EqualFold(ComposerVendor(phpPackage), portOwner)
}

// Maintenance summarises how actively a repository is looked after.
type Maintenance struct {
	Status string
	Label  string
	Since  *time.Time
}

// Maintenance statuses, from best to worst.
const (
	Active   = "active"
	Quiet    = "quiet"
	Stale    = "stale"
	Archived = "archived"
	Unknown  = "unknown"
)

// AssessMaintenance rates a repository by its latest push or release:
// active within 90 days, quiet within a year, stale after that.
func AssessMaintenance(now time.Time, pushedAt, releasedAt *time.Time, archived bool) Maintenance {
	latest := pushedAt
	if releasedAt != nil && (latest == nil || releasedAt.After(*latest)) {
		latest = releasedAt
	}

	switch {
	case archived:
		return Maintenance{Status: Archived, Label: "Archived", Since: latest}
	case latest == nil || latest.IsZero():
		return Maintenance{Status: Unknown, Label: "No activity data"}
	}

	age := now.Sub(*latest)
	switch {
	case age <= 90*24*time.Hour:
		return Maintenance{Status: Active, Label: "Active", Since: latest}
	case age <= 365*24*time.Hour:
		return Maintenance{Status: Quiet, Label: "Quiet", Since: latest}
	default:
		return Maintenance{Status: Stale, Label: "Stale", Since: latest}
	}
}

// Parity levels a port's author can declare.
const (
	ParityComplete = "complete"
	ParityPartial  = "partial"
	ParityEarly    = "early"
)

// ParityLabel is the wording Ferry shows for a parity level.
func ParityLabel(parity string) string {
	switch parity {
	case ParityComplete:
		return "Feature complete"
	case ParityPartial:
		return "Partial parity"
	case ParityEarly:
		return "Early port"
	default:
		return "Parity not declared"
	}
}

// FerryManifest is the optional ferry.json a port's author adds to the root
// of the repository to state what it ports and how complete it is.
//
// "ports" names the PHP package, or lists several when one port replaces
// more than one, such as a PDF port that covers both spatie/laravel-pdf and
// barryvdh/laravel-dompdf. The first is the main package: Ports holds it,
// AlsoPorts the rest, and parity and missing describe the main one.
type FerryManifest struct {
	Ports     string
	AlsoPorts []string
	Parity    string
	Missing   []string
}

const (
	maxMissing       = 30
	maxMissingLength = 200
	// MaxPorts caps how many PHP packages one ferry.json may list.
	MaxPorts = 30
)

// ParseFerryManifest reads ferry.json. Anything malformed is an error, so
// authors can see why their declaration isn't shown.
func ParseFerryManifest(contents string) (FerryManifest, error) {
	var raw struct {
		Ports   json.RawMessage `json:"ports"`
		Parity  string          `json:"parity"`
		Missing []string        `json:"missing"`
	}
	if err := json.Unmarshal([]byte(contents), &raw); err != nil {
		return FerryManifest{}, fmt.Errorf("ferry.json isn't valid JSON: %w", err)
	}

	ports, err := parsePorts(raw.Ports)
	if err != nil {
		return FerryManifest{}, err
	}
	m := FerryManifest{}
	if len(ports) > 0 {
		m.Ports = ports[0]
	}
	if len(ports) > 1 {
		m.AlsoPorts = ports[1:]
	}

	switch parity := strings.ToLower(strings.TrimSpace(raw.Parity)); parity {
	case "", ParityComplete, ParityPartial, ParityEarly:
		m.Parity = parity
	default:
		return FerryManifest{}, fmt.Errorf("ferry.json: parity must be complete, partial, or early, not %q", raw.Parity)
	}

	for _, item := range raw.Missing {
		item = strings.Join(strings.Fields(item), " ")
		if item == "" {
			continue
		}
		if r := []rune(item); len(r) > maxMissingLength {
			item = string(r[:maxMissingLength])
		}
		m.Missing = append(m.Missing, item)
		if len(m.Missing) == maxMissing {
			break
		}
	}
	if len(m.Missing) > 0 && m.Parity == ParityComplete {
		return FerryManifest{}, fmt.Errorf("ferry.json: a port with missing features can't declare complete parity")
	}

	return m, nil
}

// parsePorts reads "ports": one Composer name, or a list of them with the
// main package first. Names are normalized, and blanks and repeats dropped.
func parsePorts(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}

	var list []string
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		list = []string{one}
	} else if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf(`ferry.json: ports must be a Composer package name, such as "spatie/laravel-pdf", or a list of them`)
	}

	var names []string
	for _, item := range list {
		if strings.TrimSpace(item) == "" {
			continue
		}
		name, ok := NormalizeComposerName(item)
		if !ok {
			return nil, fmt.Errorf("ferry.json: %q in ports isn't a Composer package name (vendor/package)", item)
		}
		if slices.Contains(names, name) {
			continue
		}
		if len(names) == MaxPorts {
			return nil, fmt.Errorf("ferry.json: ports may list at most %d packages", MaxPorts)
		}
		names = append(names, name)
	}

	return names, nil
}

// languageMarkers are the words authors add to a PHP package's name when
// they port it: laravel-permission becomes laravel-permission-go,
// laravel-permission-rust or laravel-go-permission.
var languageMarkers = []string{"go", "golang", "rust", "rs"}

// firstParty are Laravel's own packages whose names mean one thing: a
// laravel-sanctum-go is a port of laravel/sanctum whoever publishes it.
// Names that are also everyday words for a package, such as ui, ai, mcp,
// prompts and boost, are left out.
var firstParty = []string{
	"breeze", "dusk", "fortify", "horizon", "jetstream", "octane", "passport",
	"pennant", "pulse", "reverb", "sanctum", "scout", "socialite", "telescope",
}

// firstPartyPhrases find a Laravel package called by its product name:
// "port of Laravel Sanctum" and "Laravel Sanctum for Laravel Go".
var firstPartyPhrases = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bport(?:ed)?\s+(?:of|from)\s+(?:the\s+)?\[?laravel\s+(` + strings.Join(firstParty, "|") + `)\b`),
	regexp.MustCompile(`(?i)\blaravel\s+(` + strings.Join(firstParty, "|") + `)\s+for\s+\[?laravel\s+(?:go|rust)\b`),
}

// PortCandidates lists the Composer names a repository is likely a port of,
// when its name is a PHP package's name with a language added. Names under
// the repository's own owner come first: a port published next to the
// original by the same people. Then come Laravel's own packages, whose names
// are known. Other ports need a README mention or a ferry.json, since a name
// alone can't say whose package they port.
func PortCandidates(repo Repository) []string {
	name := strings.ToLower(repo.Name)
	owner := strings.ToLower(repo.Owner)

	var bases []string
	add := func(base string) {
		base = strings.Trim(base, "-_.")
		if base != "" && base != name && !slices.Contains(bases, base) {
			bases = append(bases, base)
		}
	}

	for _, marker := range languageMarkers {
		for _, sep := range []string{"-", "_", "."} {
			if base, ok := strings.CutSuffix(name, sep+marker); ok {
				add(base)
			}
			if base, ok := strings.CutPrefix(name, marker+sep); ok {
				add(base)
			}
		}
		// laravel-go-permission, laravel-rust-backup
		if rest, ok := strings.CutPrefix(name, "laravel-"+marker+"-"); ok {
			add("laravel-" + rest)
		}
	}

	candidates := make([]string, 0, len(bases))
	for _, base := range bases {
		if composer, ok := NormalizeComposerName(owner + "/" + base); ok {
			candidates = append(candidates, composer)
		}
	}

	// laravel-sanctum on its own counts too: Ferry only lists Laravel Go and
	// Laravel Rust packages, so it can't be the original.
	for _, base := range append(bases, name) {
		product, ok := strings.CutPrefix(base, "laravel-")
		if composer := "laravel/" + product; ok && slices.Contains(firstParty, product) && !slices.Contains(candidates, composer) {
			candidates = append(candidates, composer)
		}
	}

	return candidates
}
