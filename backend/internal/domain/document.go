package domain

import (
	"errors"
	"time"
)

// Kinds of document the assistant writes for a person.
const (
	DocumentResearch = "research" // the research gathered before a plan
	DocumentPlan     = "plan"     // the plan itself (written by a later step)
)

const (
	// MaxDocumentContentBytes bounds the readable text of one document.
	MaxDocumentContentBytes = 256 << 10
	// MaxDocumentDataBytes bounds the structured data kept beside it.
	MaxDocumentDataBytes = 256 << 10
	// MaxDocumentsPerAccount is how many documents one person keeps. Past it, saving is refused until they delete some:
	// something the person may want is never dropped silently.
	MaxDocumentsPerAccount = 200
)

// DocumentFilter narrows a list. An empty field matches anything.
type DocumentFilter struct {
	ProjectID      string
	ConversationID string
	Kind           string
}

// ErrLibraryFull means the account already keeps MaxDocumentsPerAccount documents.
var ErrLibraryFull = errors.New("the document library is full")

// Document is something the assistant wrote for a person (the research before a plan, later the plan), kept on this
// machine in their library. It is the person's own data: it is never sent to the AI service to be stored, never part
// of a project's generated code, and only they can read or delete it.
type Document struct {
	ID string `gorm:"primaryKey;size:64"`
	// Identity: the same account, conversation, message, kind and name is the same document, so saving it again
	// replaces it. Each message the assistant announces a document in keeps its own, so earlier research stays.
	AccountID      string `gorm:"index:idx_document_account,priority:1;index:idx_document_identity,unique,priority:1;size:64;not null"`
	ConversationID string `gorm:"index:idx_document_identity,unique,priority:2;index;size:64"`
	// MessageID is the assistant message that announced the document, so the chat can offer to open it again.
	MessageID string `gorm:"index:idx_document_identity,unique,priority:3;size:64"`
	Kind      string `gorm:"index:idx_document_identity,unique,priority:4;size:16;not null"`
	Name      string `gorm:"index:idx_document_identity,unique,priority:5;size:120;not null"`
	// ProjectID is the project the assistant was working in. The document stays when the project is deleted.
	ProjectID string `gorm:"index;size:64"`
	Title     string `gorm:"size:200;not null"`
	MimeType  string `gorm:"size:64;not null"`
	// Content is the text the person reads (Markdown). It comes from an AI that read web pages: untrusted text.
	Content string `gorm:"type:text;not null"`
	// Data is the structured form (JSON text) kept for later steps; empty when there is none.
	Data      string `gorm:"type:text"`
	CreatedAt time.Time
	UpdatedAt time.Time `gorm:"index:idx_document_account,priority:2"`
}

// DocumentSummary is a document without its text, for lists.
type DocumentSummary struct {
	ID             string
	ConversationID string
	MessageID      string
	Kind           string
	Name           string
	ProjectID      string
	Title          string
	MimeType       string
	// Size is the length of the content in characters.
	Size      int
	CreatedAt time.Time
	UpdatedAt time.Time
}
