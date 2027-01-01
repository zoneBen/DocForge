// Package clauses manages the clause library, default/customer clause
// bindings, document clause snapshot resolution and placeholder expansion.
package clauses

import (
	"strconv"
	"time"
)

// ClauseDTO is the API representation of a clause library entry.
type ClauseDTO struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Category  string `json:"category"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Enabled   bool   `json:"enabled"`
	SortNo    int    `json:"sort_no"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// ClauseInput is the create/update payload for a clause.
type ClauseInput struct {
	Code     string `json:"code,omitempty"`
	Category string `json:"category,omitempty"`
	Title    string `json:"title,omitempty"`
	Content  string `json:"content,omitempty"`
	Enabled  *bool  `json:"enabled,omitempty"`
	SortNo   *int   `json:"sort_no,omitempty"`
}

// ClauseRow is the persisted clause row.
type ClauseRow struct {
	ID        int64
	Code      string
	Category  string
	Title     string
	Content   string
	Enabled   bool
	SortNo    int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ToDTO converts a row to its API form.
func (c ClauseRow) ToDTO() ClauseDTO {
	return ClauseDTO{
		ID:        strconv.FormatInt(c.ID, 10),
		Code:      c.Code,
		Category:  c.Category,
		Title:     c.Title,
		Content:   c.Content,
		Enabled:   c.Enabled,
		SortNo:    c.SortNo,
		CreatedAt: c.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: c.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// BindingItem is one clause bound in a group.
type BindingItem struct {
	ClauseID string `json:"clause_id"`
	Code     string `json:"code"`
	Category string `json:"category"`
	Title    string `json:"title"`
	Content  string `json:"content"`
	Enabled  bool   `json:"enabled"`
	SeqNo    int    `json:"seq_no"`
}

// BindingDTO is the configured group for a (doc type, optional customer).
type BindingDTO struct {
	DocTypeID  string        `json:"doc_type_id"`
	CustomerID string        `json:"customer_id"`
	Items      []BindingItem `json:"items"`
	// Inherited is true when a customer-specific group is empty and the
	// default group applies instead.
	Inherited      bool          `json:"inherited"`
	EffectiveItems []BindingItem `json:"effective_items"`
}

// ResolvedClause is the clause snapshot source used by documents.
type ResolvedClause struct {
	ClauseID *int64
	Title    string
	Content  string
}
