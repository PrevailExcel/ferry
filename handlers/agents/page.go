package agents

import (
	"go.laravel.com/head"
	"go.laravel.com/web"

	"app/present"
)

type Page struct {
	Base string
}

// Show is the page that explains how to connect an agent to Ferry.
func Show(r *web.Request) *web.Response {
	head.Merge(r, head.Head{
		Title:       "Ferry for AI agents: MCP server, API and skill",
		Description: "Connect Claude Code, Cursor, VS Code or any MCP client to Ferry, so your agent finds Laravel Go and Laravel Rust packages before writing its own.",
	})

	return web.View("agents", Page{Base: present.Base(r)})
}
