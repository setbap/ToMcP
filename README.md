# ToMcP

ToMcP (**ToDo MCP**) is a small terminal note-taking app written in Go. It is a learning project for building a Bubble Tea TUI, storing data in SQLite, and exposing the same data through the Model Context Protocol (MCP).

![ToMcP screenshot](assets/tomcp-screenshot.png)

## Features

- Two-panel terminal interface: note titles on the left and rendered Markdown on the right.
- Create, edit, rename, delete, and search notes.
- Markdown rendering with a scrollable read viewport for long notes.
- SQLite persistence, ordered by most recently updated note.
- Live search across both titles and note content.
- Built-in Streamable HTTP MCP server, started with the TUI.
- Persistent selection, dynamic status bar, and MCP connection status.

## Requirements

- Go 1.26 or newer.

## Run

```sh
go run ./cmd/tomcp
```

Build a binary instead:

```sh
go build -o tomcp ./cmd/tomcp
./tomcp
```

Notes are stored in `~/.tomcp/notes.db`. Existing installations from the earlier Boncp name continue to use `~/.boncp/notes.db` when that file already exists.

Useful flags:

```sh
# Start MCP without the terminal UI.
go run ./cmd/tomcp --mcp-only

# Choose another database or MCP address.
go run ./cmd/tomcp --db-path /path/to/notes.db --mcp-addr 127.0.0.1:9000
```

## Keyboard shortcuts

| Context | Keys | Action |
| --- | --- | --- |
| List | `↑/↓` or `j/k` | Select a note |
| List | `Enter` | Open the selected note |
| List | `n` | Create a note |
| List | `d` / `r` | Delete / rename the selected note |
| List | `/` | Search titles and content live |
| List | `q` or `Ctrl+C` | Quit |
| View | `↑/↓` | Scroll long Markdown content |
| View | `Enter` / `Esc` | Edit / return to the list |
| Edit | `Ctrl+S` / `Esc` | Save / save and return to view |
| Any list view | `?` | Toggle keyboard help |

When creating a note, Tab moves through **Title → Content → Create note**. Enter adds a newline in Content; Enter on Create note, or `Ctrl+Enter` in Content, saves it.

## MCP server

Running ToMcP starts a local [Streamable HTTP MCP](https://modelcontextprotocol.io/specification/2025-06-18/basic/transports) server at:

```text
http://127.0.0.1:8765/mcp
```

Use the MCP Inspector to test it:

```sh
npx @modelcontextprotocol/inspector
```

Choose **Streamable HTTP** and enter the endpoint above. Available tools:

| Tool | Purpose |
| --- | --- |
| `create_note` | Create a note from `title` and `content`. |
| `get_note` | Retrieve a note’s complete Markdown content by `id`. |
| `search_notes` | Search titles and content, returning up to 50 matches. |
| `list_notes` | List note IDs, titles, and update times. |
| `update_note` | Update a note title and/or content by `id`. |
| `delete_note` | Delete one note by `id`, or by an unambiguous exact title. |

## Code structure

```text
cmd/tomcp/        CLI flags, database lifecycle, TUI and MCP startup
internal/note/    Note model and update type
internal/store/   SQLite schema, migrations, CRUD, search, settings
internal/tui/     Bubble Tea model, views, keyboard handling, Markdown viewport
internal/mcp/     Streamable HTTP MCP server and tool definitions
```

## Development

```sh
go test ./...
go vet ./...
go build ./cmd/tomcp
```

The test suite covers SQLite behavior, TUI state/layout regressions, and MCP calls over a real Streamable HTTP test server.
