package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func withSkill(t *testing.T, client interface{ Context() context.Context }, pkg models.Package, name, path string) {
	t.Helper()
	description := "Use " + name + " in a Laravel Go app."
	skill := models.Skill{PackageID: pkg.ID, Name: name, Description: &description, Path: path}
	if err := model.Create(client.Context(), &skill); err != nil {
		t.Fatal(err)
	}
}

func mcpCall(t *testing.T, client *laraveltest.Client, body string) map[string]any {
	t.Helper()
	res := client.PostBody("/mcp", "application/json", []byte(body)).AssertOK()

	var decoded map[string]any
	if err := json.Unmarshal([]byte(res.Body), &decoded); err != nil {
		t.Fatalf("MCP answered %s", res.Body)
	}

	return decoded
}

func toolText(t *testing.T, answer map[string]any) (string, map[string]any) {
	t.Helper()
	result, ok := answer["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result in %v", answer)
	}
	text := result["content"].([]any)[0].(map[string]any)["text"].(string)
	structured, _ := result["structuredContent"].(map[string]any)

	return text, structured
}

func TestTheMCPServerInitializesAndListsTools(t *testing.T) {
	client := tests.New(t)

	init := mcpCall(t, client, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	if init["result"].(map[string]any)["serverInfo"].(map[string]any)["name"] != "ferry" {
		t.Fatalf("initialize = %v", init)
	}

	client.PostBody("/mcp", "application/json", []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)).
		AssertStatus(http.StatusAccepted)

	list := mcpCall(t, client, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	var names []string
	for _, tool := range list["result"].(map[string]any)["tools"].([]any) {
		names = append(names, tool.(map[string]any)["name"].(string))
	}
	if strings.Join(names, ",") != "search_packages,get_package,find_ports,plan_migration,list_categories,request_port" {
		t.Fatalf("tools = %v", names)
	}

	client.Get("/mcp").AssertStatus(http.StatusMethodNotAllowed)
}

func TestTheMCPSearchFindsPackagesAndSkills(t *testing.T) {
	client := tests.New(t)
	pkg := client.Create(factories.Package.State(factories.PortOf("unicodeveloper/laravel-paystack")))
	withSkill(t, client, pkg, "paystack-checkout", "skills/paystack-checkout/SKILL.md")
	client.Create(factories.Package.State(factories.HiddenPackage))

	text, structured := toolText(t, mcpCall(t, client, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"search_packages","arguments":{"query":"paystack-checkout"}}}`))
	if !strings.Contains(text, pkg.RepoName) || !strings.Contains(text, "go get "+pkg.Module) {
		t.Fatalf("search text = %s", text)
	}
	if structured["total"].(float64) != 1 {
		t.Fatalf("structured = %v", structured)
	}

	text, _ = toolText(t, mcpCall(t, client, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"search_packages","arguments":{"agent_ready":true}}}`))
	if !strings.Contains(text, pkg.RepoName) {
		t.Fatalf("agent-ready search = %s", text)
	}
}

func TestTheMCPGetPackageReturnsSkillsAndSiblings(t *testing.T) {
	client := tests.New(t)
	goPkg := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission")))
	rustPkg := client.Create(factories.Package.State(factories.Rust, factories.PortOf("spatie/laravel-permission")))
	withSkill(t, client, goPkg, "roles", ".agents/skills/roles/SKILL.md")

	text, structured := toolText(t, mcpCall(t, client, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"get_package","arguments":{"module":"`+goPkg.Module+`"}}}`))
	for _, want := range []string{"# " + goPkg.RepoName, "go get " + goPkg.Module, "## Agent skills", "cp -r /tmp/" + goPkg.RepoName + "/.agents/skills/roles .agents/skills/roles", rustPkg.RepoName} {
		if !strings.Contains(text, want) {
			t.Errorf("get_package text is missing %q:\n%s", want, text)
		}
	}
	if len(structured["siblings"].([]any)) != 1 {
		t.Fatalf("siblings = %v", structured["siblings"])
	}

	answer := mcpCall(t, client, `{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"get_package","arguments":{"module":"github.com/nobody/nothing"}}}`)
	if answer["result"].(map[string]any)["isError"] != true {
		t.Fatalf("unknown package = %v", answer)
	}
}

func TestTheMCPFindsAndRequestsPorts(t *testing.T) {
	client := tests.New(t)
	fakePackagist(httpclienttest.New(client))
	goPkg := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission")))

	text, structured := toolText(t, mcpCall(t, client, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"find_ports","arguments":{"php_package":"Spatie/Laravel-Permission"}}}`))
	if !strings.Contains(text, goPkg.RepoName) || !strings.Contains(text, "No Laravel Rust port is listed yet") {
		t.Fatalf("find_ports = %s", text)
	}
	if len(structured["go"].([]any)) != 1 || len(structured["rust"].([]any)) != 0 {
		t.Fatalf("structured = %v", structured)
	}

	mcpCall(t, client, `{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"request_port","arguments":{"php_package":"spatie/laravel-backup"}}}`)
	_, structured = toolText(t, mcpCall(t, client, `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"request_port","arguments":{"php_package":"spatie/laravel-backup"}}}`))
	if structured["port_requests"].(float64) != 2 {
		t.Fatalf("votes = %v", structured)
	}
	client.AssertDatabaseHas("port_requests", db.Values{"php_package": "spatie/laravel-backup", "votes": 2})

	answer := mcpCall(t, client, `{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"request_port","arguments":{"php_package":"not a package"}}}`)
	if answer["result"].(map[string]any)["isError"] != true {
		t.Fatalf("bad name = %v", answer)
	}
}

func TestTheAPIListsAndShowsPackages(t *testing.T) {
	client := tests.New(t)
	goPkg := client.Create(factories.Package)
	rustPkg := client.Create(factories.Package.State(factories.Rust))
	withSkill(t, client, rustPkg, "models", "skills/models/SKILL.md")

	client.GetJSON("/api/packages?language=rust").
		AssertOK().
		AssertJSONCount("data", 1).
		AssertJSONPath("data.0.name", rustPkg.RepoName).
		AssertJSONPath("data.0.install", "cargo add "+rustPkg.Module).
		AssertJSONPath("data.0.agent_ready", true).
		AssertJSONPath("meta.total", 1)

	client.GetJSON("/api/packages/go/"+goPkg.RepoOwner+"/"+goPkg.RepoName).
		AssertOK().
		AssertJSONPath("data.module", goPkg.Module).
		AssertJSONPathWhere("data.markdown_url", func(u string) bool {
			return strings.HasSuffix(u, "/packages/go/"+goPkg.RepoOwner+"/"+goPkg.RepoName+"?format=md")
		})

	client.GetJSON("/api/packages/go/nobody/nothing").AssertStatus(http.StatusNotFound)
	client.GetJSON("/api/ports?php_package=bad name").AssertStatus(http.StatusUnprocessableEntity)
	client.GetJSON("/api/categories").AssertOK()
}

func TestTheAPIRecordsPortRequests(t *testing.T) {
	client := tests.New(t)

	client.PostJSON("/api/port-requests", map[string]string{"php_package": "spatie/laravel-backup"}).
		AssertStatus(http.StatusCreated).
		AssertJSONPath("data.port_requests", 1)
}

func TestLLMsTxtAndMarkdownPages(t *testing.T) {
	client := tests.New(t)
	goPkg := client.Create(factories.Package.State(factories.PortOf("unicodeveloper/laravel-paystack")))
	skillRepo := client.Create(factories.Package.State(factories.SkillRepository))
	withSkill(t, client, skillRepo, "queues", "SKILL.md")

	client.Get("/llms.txt").
		AssertOK().
		AssertHeaderContains("Content-Type", "text/plain").
		AssertSee("# Ferry").
		AssertSee("## Laravel Go packages").
		AssertSee("## Agent skills").
		AssertSee(goPkg.RepoName).
		AssertSee("/mcp")

	client.Get("/llms-full.txt").AssertOK().AssertSee("### " + goPkg.RepoName)

	client.Get("/packages/go/"+goPkg.RepoOwner+"/"+goPkg.RepoName+"?format=md").
		AssertOK().
		AssertHeaderContains("Content-Type", "text/markdown").
		AssertSee("# " + goPkg.RepoName).
		AssertSee("go get " + goPkg.Module).
		AssertSee("unicodeveloper/laravel-paystack")

	client.WithHeader("Accept", "text/markdown").
		Get("/packages/go/" + skillRepo.RepoOwner + "/" + skillRepo.RepoName).
		AssertOK().
		AssertSee("agent skill").
		AssertSee(".agents/skills/queues")
}

func TestTheAgentsPageAndSkillPages(t *testing.T) {
	client := tests.New(t)
	skillRepo := client.Create(factories.Package.State(factories.SkillRepository))
	withSkill(t, client, skillRepo, "queues", "skills/queues/SKILL.md")

	client.Get("/agents").AssertOK().AssertSee("claude mcp add --transport http ferry").AssertSee("search_packages")
	client.Get("/packages/go/" + skillRepo.RepoOwner + "/" + skillRepo.RepoName).
		AssertOK().
		AssertSee("Skills in this repository").
		AssertSee("queues").
		AssertDontSee("go get ")
	client.Get("/packages?kind=skill").AssertOK().AssertSee(skillRepo.RepoName)
}
