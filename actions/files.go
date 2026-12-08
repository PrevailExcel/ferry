package actions

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"

	"app/services"
	"app/support/catalog"
)

// repoFiles reads a repository's files with one GitHub API call: the tree
// lists every path, and contents come from raw.githubusercontent.com, which
// doesn't count against the API's hourly limit. Reading a file the tree
// doesn't list costs nothing at all.
type repoFiles struct {
	repo  catalog.Repository
	ref   string
	paths map[string]bool // nil when the tree couldn't be read
	list  []string
}

func listFiles(ctx context.Context, repo catalog.Repository, branch string) *repoFiles {
	type tree struct {
		Tree []struct {
			Path string `json:"path"`
			Type string `json:"type"`
		} `json:"tree"`
	}

	if branch == "" {
		branch = "HEAD"
	}
	files := &repoFiles{repo: repo, ref: branch}

	res, err := services.From(ctx).GitHub.AcceptJSON().
		QueryParam("recursive", "1").
		Get(ctx, "/repos/"+repo.FullName()+"/git/trees/"+url.PathEscape(branch))
	if err != nil || !res.Successful() {
		return files
	}
	found, err := res.JSON[tree]()
	if err != nil {
		return files
	}

	files.paths = map[string]bool{}
	for _, entry := range found.Tree {
		if entry.Type == "blob" {
			files.paths[entry.Path] = true
			files.list = append(files.list, entry.Path)
		}
	}

	return files
}

// has reports whether the repository may have a file: when the tree
// couldn't be read, every file is worth trying.
func (f *repoFiles) has(name string) bool {
	return f.paths == nil || f.paths[name]
}

// read returns a file's contents, and false when it doesn't exist.
func (f *repoFiles) read(ctx context.Context, name string) (string, bool, error) {
	if !f.has(name) {
		return "", false, nil
	}

	segments := strings.Split(name, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}

	res, err := services.From(ctx).Raw.Get(ctx, "/"+f.repo.Owner+"/"+f.repo.Name+"/"+url.PathEscape(f.ref)+"/"+strings.Join(segments, "/"))
	if err != nil {
		return "", false, err
	}
	if res.Status == http.StatusNotFound {
		return "", false, nil
	}
	if err := res.EnsureSuccessful(); err != nil {
		return "", false, fmt.Errorf("reading %s from %s: %w", name, f.repo.FullName(), err)
	}

	return res.Text(), true, nil
}

// readme is the README at the root, whatever its name and extension.
func (f *repoFiles) readme() string {
	if f.paths == nil {
		return "README.md"
	}
	best := ""
	for _, p := range f.list {
		if strings.Contains(p, "/") {
			continue
		}
		base := strings.ToLower(strings.TrimSuffix(p, path.Ext(p)))
		if base == "readme" && (best == "" || strings.EqualFold(p, "README.md")) {
			best = p
		}
	}

	return best
}

// skillPaths lists the SKILL.md files worth reading, or none when the tree
// couldn't be read.
func (f *repoFiles) skillPaths() []string {
	return catalog.FindSkillFiles(f.list)
}
