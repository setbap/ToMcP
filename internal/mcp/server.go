package mcpserver

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/setbap/ToMcP/internal/note"
	"github.com/setbap/ToMcP/internal/store"
)

type Server struct{ HTTP *http.Server }

func New(addr string, db *store.Store) *Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "tomcp", Version: "1.0.0"}, nil)
	registerTools(server, db)
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil))
	return &Server{HTTP: &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}}
}

func (s *Server) Serve(listener net.Listener) error  { return s.HTTP.Serve(listener) }
func (s *Server) Shutdown(ctx context.Context) error { return s.HTTP.Shutdown(ctx) }

type createInput struct {
	Title   string `json:"title" jsonschema:"required note title"`
	Content string `json:"content" jsonschema:"Markdown note content"`
}
type createOutput struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
}
type getInput struct {
	ID string `json:"id" jsonschema:"required note ID"`
}
type getOutput struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
type searchInput struct {
	Text string `json:"text" jsonschema:"text to search in titles and content"`
}
type notePreview struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	ContentPreview string    `json:"content_preview"`
	UpdatedAt      time.Time `json:"updated_at"`
}
type searchOutput struct {
	Notes []notePreview `json:"notes"`
}
type listOutput struct {
	Notes []listNote `json:"notes"`
}
type listNote struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	UpdatedAt time.Time `json:"updated_at"`
}
type deleteInput struct {
	ID    *string `json:"id,omitempty"`
	Title *string `json:"title,omitempty"`
}
type deleteOutput struct {
	Deleted int `json:"deleted"`
}
type updateInput struct {
	ID      string  `json:"id" jsonschema:"required note ID"`
	Title   *string `json:"title,omitempty"`
	Content *string `json:"content,omitempty"`
}
type updateOutput struct {
	ID        string    `json:"id"`
	UpdatedAt time.Time `json:"updated_at"`
}

func registerTools(server *mcp.Server, db *store.Store) {
	mcp.AddTool(server, &mcp.Tool{Name: "create_note", Description: "Create a Markdown note."}, func(ctx context.Context, _ *mcp.CallToolRequest, in createInput) (*mcp.CallToolResult, createOutput, error) {
		n, err := db.Create(ctx, in.Title, in.Content)
		if err != nil {
			return nil, createOutput{}, err
		}
		return textResult("Created note: " + n.Title), createOutput{ID: n.ID, Title: n.Title, CreatedAt: n.CreatedAt}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "get_note", Description: "Get one note with its full Markdown content by ID."}, func(ctx context.Context, _ *mcp.CallToolRequest, in getInput) (*mcp.CallToolResult, getOutput, error) {
		if strings.TrimSpace(in.ID) == "" {
			return nil, getOutput{}, fmt.Errorf("id is required")
		}
		n, err := db.Get(ctx, in.ID)
		if err != nil {
			return nil, getOutput{}, err
		}
		return textResult("Retrieved note: " + n.Title), getOutput{n.ID, n.Title, n.Content, n.CreatedAt, n.UpdatedAt}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "search_notes", Description: "Search note titles and content."}, func(ctx context.Context, _ *mcp.CallToolRequest, in searchInput) (*mcp.CallToolResult, searchOutput, error) {
		notes, err := db.Search(ctx, in.Text, 50)
		if err != nil {
			return nil, searchOutput{}, err
		}
		out := make([]notePreview, 0, len(notes))
		for _, n := range notes {
			out = append(out, notePreview{n.ID, n.Title, store.Preview(n.Content), n.UpdatedAt})
		}
		return textResult(fmt.Sprintf("Found %d notes", len(out))), searchOutput{Notes: out}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "delete_note", Description: "Delete one note by ID or one unambiguous exact title."}, func(ctx context.Context, _ *mcp.CallToolRequest, in deleteInput) (*mcp.CallToolResult, deleteOutput, error) {
		if in.ID != nil && in.Title != nil {
			return nil, deleteOutput{}, fmt.Errorf("provide exactly one of id or title")
		}
		if in.ID == nil && in.Title == nil {
			return nil, deleteOutput{}, fmt.Errorf("provide id or title")
		}
		var err error
		if in.ID != nil {
			err = db.Delete(ctx, *in.ID)
		} else {
			err = db.DeleteByTitle(ctx, *in.Title)
		}
		if err != nil {
			return nil, deleteOutput{}, err
		}
		return textResult("Deleted note"), deleteOutput{Deleted: 1}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "list_notes", Description: "List notes ordered by most recently updated."}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, listOutput, error) {
		notes, err := db.List(ctx)
		if err != nil {
			return nil, listOutput{}, err
		}
		out := listOutput{Notes: make([]listNote, 0, len(notes))}
		for _, n := range notes {
			out.Notes = append(out.Notes, listNote{n.ID, n.Title, n.UpdatedAt})
		}
		return textResult(fmt.Sprintf("Listed %d notes", len(out.Notes))), out, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "update_note", Description: "Update a note title and/or Markdown content."}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateInput) (*mcp.CallToolResult, updateOutput, error) {
		if strings.TrimSpace(in.ID) == "" {
			return nil, updateOutput{}, fmt.Errorf("id is required")
		}
		n, err := db.Update(ctx, in.ID, note.Update{Title: in.Title, Content: in.Content})
		if err != nil {
			return nil, updateOutput{}, err
		}
		return textResult("Updated note: " + n.Title), updateOutput{n.ID, n.UpdatedAt}, nil
	})
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}
