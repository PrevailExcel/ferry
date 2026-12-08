package catalog

import (
	"reflect"
	"testing"
)

func TestFindSkillFiles(t *testing.T) {
	got := FindSkillFiles([]string{
		"README.md",
		".agents/skills/paystack/SKILL.md",
		"SKILL.md",
		"node_modules/x/SKILL.md",
		"vendor/y/SKILL.md",
		"skills/webhooks/SKILL.md",
		"skills/webhooks/reference.md",
		"docs/NOT-SKILL.md",
	})
	want := []string{"SKILL.md", "skills/webhooks/SKILL.md", ".agents/skills/paystack/SKILL.md"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseSkill(t *testing.T) {
	contents := "---\nname: paystack-payments\ndescription: >\n  Take Paystack payments in a Laravel Go app,\n  verify them, and handle webhooks.\nmetadata:\n  version: 1\n---\n\n# Paystack\n\nUse go.laravel.com packages.\n"

	skill, ok := ParseSkill(".agents/skills/paystack/SKILL.md", contents)
	if !ok {
		t.Fatal("expected a skill")
	}
	if skill.Name != "paystack-payments" {
		t.Fatalf("name = %q", skill.Name)
	}
	if skill.Description != "Take Paystack payments in a Laravel Go app, verify them, and handle webhooks." {
		t.Fatalf("description = %q", skill.Description)
	}
	if skill.Dir() != ".agents/skills/paystack" || skill.FolderName("repo") != "paystack" {
		t.Fatalf("dir = %q, folder = %q", skill.Dir(), skill.FolderName("repo"))
	}
	if skill.Body != "\n# Paystack\n\nUse go.laravel.com packages.\n" {
		t.Fatalf("body = %q", skill.Body)
	}
}

func TestParseSkillQuotedAndCRLF(t *testing.T) {
	skill, ok := ParseSkill("SKILL.md", "---\r\nname: \"queues\"\r\ndescription: 'Use Laravel Rust''s queues'\r\n---\r\nBody\r\n")
	if !ok || skill.Name != "queues" || skill.Description != "Use Laravel Rust's queues" {
		t.Fatalf("got %+v %v", skill, ok)
	}
	if skill.Dir() != "" || skill.FolderName("my-repo") != "queues" {
		t.Fatalf("root skill folder = %q", skill.FolderName("my-repo"))
	}
}

func TestParseSkillRejectsFilesWithoutFrontMatter(t *testing.T) {
	for _, contents := range []string{"# Just a readme", "---\nunrelated: true\n---\n", "---\nname: x\n"} {
		if _, ok := ParseSkill("SKILL.md", contents); ok {
			t.Errorf("%q should be rejected", contents)
		}
	}
}

func TestSkillLanguage(t *testing.T) {
	goSkill := Skill{Name: "x", Description: "Writing Laravel Go apps", Body: "Import go.laravel.com/web."}
	rustSkill := Skill{Name: "y", Description: "Laravel Rust models", Body: "Add laravel-rust to Cargo.toml."}
	plain := Skill{Name: "z", Description: "Writing React apps"}

	if lang, ok := SkillLanguage(goSkill); !ok || lang != Go {
		t.Fatalf("go skill = %v %v", lang, ok)
	}
	if lang, ok := SkillLanguage(rustSkill); !ok || lang != Rust {
		t.Fatalf("rust skill = %v %v", lang, ok)
	}
	if _, ok := SkillLanguage(plain); ok {
		t.Fatal("plain skill should not count")
	}
	if lang, _ := SkillLanguage(plain, rustSkill); lang != Rust {
		t.Fatalf("mixed = %v", lang)
	}
}

func TestSkillInstallCommand(t *testing.T) {
	repo := Repository{Owner: "prevailexcel", Name: "laravel-go-paystack"}

	nested := SkillInstallCommand(repo, Skill{Name: "paystack", Path: "skills/paystack/SKILL.md"})
	want := "git clone --depth 1 https://github.com/prevailexcel/laravel-go-paystack /tmp/laravel-go-paystack && rm -rf /tmp/laravel-go-paystack/.git && mkdir -p .agents/skills && cp -r /tmp/laravel-go-paystack/skills/paystack .agents/skills/paystack && rm -rf /tmp/laravel-go-paystack"
	if nested != want {
		t.Fatalf("nested:\n%s\nwant:\n%s", nested, want)
	}

	root := SkillInstallCommand(repo, Skill{Name: "paystack", Path: "SKILL.md"})
	if root != "git clone --depth 1 https://github.com/prevailexcel/laravel-go-paystack /tmp/laravel-go-paystack && rm -rf /tmp/laravel-go-paystack/.git && mkdir -p .agents/skills && cp -r /tmp/laravel-go-paystack .agents/skills/paystack && rm -rf /tmp/laravel-go-paystack" {
		t.Fatalf("root: %s", root)
	}
}
