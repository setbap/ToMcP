package mcpserver

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/setbap/ToMcP/internal/store"
)

func TestTools(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "notes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	httpServer := httptest.NewServer(New("", db).HTTP.Handler)
	defer httpServer.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: httpServer.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	call := func(name string, args map[string]any) *mcp.CallToolResult {
		t.Helper()
		r, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if r.IsError {
			t.Fatalf("%s result error", name)
		}
		return r
	}
	call("create_note", map[string]any{"title": "Plan", "content": "# hello world"})
	items, err := db.List(context.Background())
	if err != nil || len(items) != 1 {
		t.Fatalf("create failed: %v %#v", err, items)
	}
	got := call("get_note", map[string]any{"id": items[0].ID})
	output, ok := got.StructuredContent.(map[string]any)
	if !ok || output["content"] != "# hello world" {
		t.Fatalf("get_note did not return full content: %#v", got.StructuredContent)
	}
	call("search_notes", map[string]any{"text": "hello"})
	call("list_notes", map[string]any{})
	call("update_note", map[string]any{"id": items[0].ID, "content": "updated"})
	call("delete_note", map[string]any{"id": items[0].ID})
	items, _ = db.List(context.Background())
	if len(items) != 0 {
		t.Fatal("delete failed")
	}
}
