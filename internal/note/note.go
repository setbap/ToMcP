package note

import "time"

// Note is a persisted Markdown note.
type Note struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Update describes fields to mutate. Nil means leave unchanged.
type Update struct {
	Title   *string
	Content *string
}
