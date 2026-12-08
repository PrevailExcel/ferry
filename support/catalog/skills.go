package catalog

import (
	"bufio"
	"path"
	"slices"
	"strings"
)

// MaxSkills caps how many skills Ferry reads from one repository.
const MaxSkills = 30

// Skill is an agent skill: a SKILL.md file with a name and a description in
// its front matter, as Laravel Go's own skills are written.
type Skill struct {
	Name        string
	Description string
	Path        string
	Body        string
}

// Dir is the folder holding the skill, which is what gets copied into an
// app's .agents/skills directory.
func (s Skill) Dir() string {
	dir := path.Dir(s.Path)
	if dir == "." {
		return ""
	}

	return dir
}

// FolderName is the name the skill's folder takes in .agents/skills.
func (s Skill) FolderName(repoName string) string {
	if dir := s.Dir(); dir != "" {
		return path.Base(dir)
	}
	if s.Name != "" {
		return s.Name
	}

	return repoName
}

// FindSkillFiles picks the SKILL.md files out of a repository's file list,
// skipping vendored and generated folders, shallowest first.
func FindSkillFiles(paths []string) []string {
	var found []string
	for _, p := range paths {
		if path.Base(p) != "SKILL.md" || inIgnoredFolder(p) {
			continue
		}
		found = append(found, p)
	}

	slices.SortFunc(found, func(a, b string) int {
		if da, db := strings.Count(a, "/"), strings.Count(b, "/"); da != db {
			return da - db
		}

		return strings.Compare(a, b)
	})

	return found[:min(len(found), MaxSkills)]
}

func inIgnoredFolder(p string) bool {
	for _, part := range strings.Split(path.Dir(p), "/") {
		switch part {
		case "node_modules", "vendor", "target", "dist", "build", "testdata", ".git":
			return true
		}
	}

	return false
}

// ParseSkill reads a SKILL.md. A skill needs front matter with at least a
// name or a description, as agents decide when to load a skill from them.
func ParseSkill(skillPath, contents string) (Skill, bool) {
	front, body, ok := splitFrontMatter(contents)
	if !ok {
		return Skill{}, false
	}

	fields := parseFrontMatter(front)
	skill := Skill{
		Name:        fields["name"],
		Description: fields["description"],
		Path:        skillPath,
		Body:        body,
	}
	if skill.Name == "" && skill.Description == "" {
		return Skill{}, false
	}
	if skill.Name == "" {
		skill.Name = skill.FolderName("skill")
	}

	return skill, true
}

func splitFrontMatter(contents string) (string, string, bool) {
	contents = strings.TrimPrefix(contents, "\ufeff")
	contents = strings.ReplaceAll(contents, "\r\n", "\n")
	if !strings.HasPrefix(contents, "---\n") {
		return "", "", false
	}

	rest := contents[4:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return "", "", false
	}

	body := rest[end+4:]
	if i := strings.IndexByte(body, '\n'); i >= 0 {
		body = body[i+1:]
	} else {
		body = ""
	}

	return rest[:end], body, true
}

// parseFrontMatter reads the top-level scalar keys of YAML front matter,
// including folded (>) and literal (|) blocks. Nested keys are ignored.
func parseFrontMatter(front string) map[string]string {
	fields := map[string]string{}
	lines := []string{}
	scanner := bufio.NewScanner(strings.NewReader(front))
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if line == "" || line[0] == ' ' || line[0] == '\t' || line[0] == '#' {
			continue
		}

		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)

		if value == "" || strings.HasPrefix(value, ">") || strings.HasPrefix(value, "|") {
			folded := !strings.HasPrefix(value, "|")
			var block []string
			for i+1 < len(lines) && (lines[i+1] == "" || lines[i+1][0] == ' ' || lines[i+1][0] == '\t') {
				i++
				block = append(block, strings.TrimSpace(lines[i]))
			}
			sep := "\n"
			if folded {
				sep = " "
			}
			fields[key] = strings.TrimSpace(strings.Join(block, sep))
			continue
		}

		fields[key] = unquoteYAML(value)
	}

	return fields
}

func unquoteYAML(value string) string {
	if len(value) >= 2 {
		switch {
		case value[0] == '"' && value[len(value)-1] == '"':
			return strings.ReplaceAll(value[1:len(value)-1], `\"`, `"`)
		case value[0] == '\'' && value[len(value)-1] == '\'':
			return strings.ReplaceAll(value[1:len(value)-1], "''", "'")
		}
	}

	return value
}

// SkillLanguage reports which framework a skill is written for, from what it
// mentions. A skill that names neither isn't a Laravel Go or Rust skill.
func SkillLanguage(skills ...Skill) (Language, bool) {
	var goHits, rustHits int
	for _, skill := range skills {
		text := strings.ToLower(skill.Name + "\n" + skill.Description + "\n" + skill.Body)
		for _, marker := range []string{GoFramework, "laravel go", "laravel for go", "laravel-go"} {
			goHits += strings.Count(text, marker)
		}
		for _, marker := range []string{RustFramework, "laravel rust", "laravel for rust"} {
			rustHits += strings.Count(text, marker)
		}
	}

	switch {
	case goHits == 0 && rustHits == 0:
		return "", false
	case rustHits > goHits:
		return Rust, true
	default:
		return Go, true
	}
}

// SkillInstallCommand copies a skill's folder into an app's .agents/skills,
// the folder Laravel Go and Laravel Rust apps keep their agent skills in.
func SkillInstallCommand(repo Repository, skill Skill) string {
	folder := skill.FolderName(repo.Name)
	tmp := "/tmp/" + repo.Name

	source := tmp
	if dir := skill.Dir(); dir != "" {
		source = tmp + "/" + dir
	}

	return "git clone --depth 1 " + repo.URL() + " " + tmp +
		" && rm -rf " + tmp + "/.git" +
		" && mkdir -p .agents/skills && cp -r " + source + " .agents/skills/" + folder +
		" && rm -rf " + tmp
}
