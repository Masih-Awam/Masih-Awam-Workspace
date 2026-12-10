package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// DocumentStore keeps the documents the assistant wrote for a person (research before a plan, later the plan) on this
// machine. Every method is scoped to one account.
type DocumentStore interface {
	SaveDocument(ctx context.Context, d *domain.Document) (*domain.Document, error)
	ListDocuments(ctx context.Context, accountID string, filter domain.DocumentFilter, limit int) ([]domain.DocumentSummary, error)
	DocumentByID(ctx context.Context, accountID, id string) (*domain.Document, error)
	DeleteDocument(ctx context.Context, accountID, id string) error
}

var (
	documentNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,119}$`)
	documentConvPattern = regexp.MustCompile(`^[A-Za-z0-9-]{0,64}$`)
)

const (
	maxDocumentTitleRunes = 200
	// documentsPath saves documents, whose text is far larger than the default API body limit; the handler checks the
	// sizes of the text and the data itself and caps the whole body.
	documentsPath           = "/api/v1/documents"
	maxDocumentRequestBytes = 1 << 20
)

type documentBody struct {
	ProjectID      string `json:"project_id"`
	ConversationID string `json:"conversation_id"`
	// MessageID is the assistant message that announced the document.
	MessageID string `json:"message_id"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Title     string `json:"title"`
	MimeType  string `json:"mime_type"`
	Content   string `json:"content"`
	// Data is the structured form of the document, as JSON text. Optional.
	Data string `json:"data"`
}

type documentSummaryDTO struct {
	ID             string `json:"id"`
	ProjectID      string `json:"project_id,omitempty"`
	ConversationID string `json:"conversation_id,omitempty"`
	MessageID      string `json:"message_id,omitempty"`
	Kind           string `json:"kind"`
	Name           string `json:"name"`
	Title          string `json:"title"`
	MimeType       string `json:"mime_type"`
	Size           int    `json:"size"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

type documentDTO struct {
	documentSummaryDTO
	Content string `json:"content"`
	Data    string `json:"data,omitempty"`
}

func timeText(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func toDocumentDTO(d *domain.Document) documentDTO {
	return documentDTO{
		documentSummaryDTO: documentSummaryDTO{
			ID: d.ID, ProjectID: d.ProjectID, ConversationID: d.ConversationID, MessageID: d.MessageID, Kind: d.Kind, Name: d.Name, Title: d.Title,
			MimeType: d.MimeType, Size: utf8.RuneCountInString(d.Content), CreatedAt: timeText(d.CreatedAt), UpdatedAt: timeText(d.UpdatedAt),
		},
		Content: d.Content,
		Data:    d.Data,
	}
}

func validDocumentKind(kind string) bool {
	return kind == domain.DocumentResearch || kind == domain.DocumentPlan
}

// documentTitle is the title the person sees: what they gave, else the first heading of the text, else the file name.
func documentTitle(given, content, name string) string {
	title := strings.TrimSpace(given)
	if title == "" {
		for _, line := range strings.Split(content, "\n") {
			if t := strings.TrimSpace(line); strings.HasPrefix(t, "#") {
				title = strings.TrimSpace(strings.TrimLeft(t, "# "))
				break
			}
		}
	}
	if title == "" {
		title = name
	}
	if utf8.RuneCountInString(title) > maxDocumentTitleRunes {
		title = string([]rune(title)[:maxDocumentTitleRunes])
	}
	return title
}

func (s *server) requireDocuments(c *fiber.Ctx) (*domain.User, bool, error) {
	user, ok, err := s.requireUser(c)
	if !ok {
		return nil, false, err
	}
	if s.opt.Documents == nil {
		return nil, false, writeProblem(c, fiber.StatusServiceUnavailable, "documents_not_configured", "The document library is not configured.")
	}
	return user, true, nil
}

// putDocument saves a document the assistant delivered, replacing the same one of the same conversation. The content is
// text from an AI that read web pages; it is stored as text and never interpreted here.
func (s *server) putDocument(c *fiber.Ctx) error {
	user, ok, err := s.requireDocuments(c)
	if !ok {
		return err
	}
	if len(c.Body()) > maxDocumentRequestBytes {
		return writeProblem(c, fiber.StatusRequestEntityTooLarge, "request_too_large", "The document is too large.")
	}
	var body documentBody
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "The request body is not valid JSON.")
	}
	if !validDocumentKind(body.Kind) {
		return writeProblem(c, fiber.StatusUnprocessableEntity, "invalid_kind", "kind must be 'research' or 'plan'.")
	}
	if !documentNamePattern.MatchString(body.Name) {
		return writeProblem(c, fiber.StatusUnprocessableEntity, "invalid_name", "name must be a file name of letters, digits, dots, dashes and underscores (at most 120 characters).")
	}
	if !documentConvPattern.MatchString(body.ConversationID) {
		return writeProblem(c, fiber.StatusUnprocessableEntity, "invalid_conversation", "conversation_id is not valid.")
	}
	if !documentConvPattern.MatchString(body.MessageID) {
		return writeProblem(c, fiber.StatusUnprocessableEntity, "invalid_message", "message_id is not valid.")
	}
	if body.MimeType != "text/markdown" {
		return writeProblem(c, fiber.StatusUnprocessableEntity, "invalid_mime_type", "mime_type must be 'text/markdown'.")
	}
	if strings.TrimSpace(body.Content) == "" || len(body.Content) > domain.MaxDocumentContentBytes || !utf8.ValidString(body.Content) {
		return writeProblem(c, fiber.StatusUnprocessableEntity, "invalid_content", "content must be non-empty text within the size limit.")
	}
	if body.Data != "" && (len(body.Data) > domain.MaxDocumentDataBytes || !json.Valid([]byte(body.Data))) {
		return writeProblem(c, fiber.StatusUnprocessableEntity, "invalid_data", "data must be valid JSON within the size limit.")
	}
	if body.ProjectID != "" {
		if !domain.ValidProjectID(body.ProjectID) {
			return writeProblem(c, fiber.StatusUnprocessableEntity, "invalid_project", "project_id is not valid.")
		}
		if s.opt.Projects != nil {
			if _, err := s.opt.Projects.ProjectByID(c.UserContext(), body.ProjectID); err != nil {
				if errors.Is(err, domain.ErrNotFound) {
					return writeProblem(c, fiber.StatusUnprocessableEntity, "unknown_project", "There is no such project.")
				}
				return projectError(c, err)
			}
		}
	}
	saved, err := s.opt.Documents.SaveDocument(c.UserContext(), &domain.Document{
		ID:             uuid.NewString(),
		AccountID:      user.ID,
		ConversationID: body.ConversationID,
		MessageID:      body.MessageID,
		Kind:           body.Kind,
		Name:           body.Name,
		ProjectID:      body.ProjectID,
		Title:          documentTitle(body.Title, body.Content, body.Name),
		MimeType:       body.MimeType,
		Content:        body.Content,
		Data:           body.Data,
	})
	if errors.Is(err, domain.ErrLibraryFull) {
		return writeProblem(c, fiber.StatusConflict, "library_full", "The library is full. Delete a document before saving another.")
	}
	if err != nil {
		return err
	}
	return c.JSON(toDocumentDTO(saved))
}

// listDocuments lists the signed-in person's documents, newest first, without their text.
func (s *server) listDocuments(c *fiber.Ctx) error {
	user, ok, err := s.requireDocuments(c)
	if !ok {
		return err
	}
	project := c.Query("project")
	if project != "" && !domain.ValidProjectID(project) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "The project id is not valid.")
	}
	kind := c.Query("kind")
	if kind != "" && !validDocumentKind(kind) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "kind must be 'research' or 'plan'.")
	}
	conversation := c.Query("conversation")
	if !documentConvPattern.MatchString(conversation) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "The conversation id is not valid.")
	}
	items, err := s.opt.Documents.ListDocuments(c.UserContext(), user.ID, domain.DocumentFilter{ProjectID: project, ConversationID: conversation, Kind: kind}, 0)
	if err != nil {
		return err
	}
	out := make([]documentSummaryDTO, 0, len(items))
	for _, d := range items {
		out = append(out, documentSummaryDTO{
			ID: d.ID, ProjectID: d.ProjectID, ConversationID: d.ConversationID, MessageID: d.MessageID, Kind: d.Kind, Name: d.Name, Title: d.Title,
			MimeType: d.MimeType, Size: d.Size, CreatedAt: timeText(d.CreatedAt), UpdatedAt: timeText(d.UpdatedAt),
		})
	}
	return c.JSON(out)
}

func (s *server) getDocument(c *fiber.Ctx) error {
	user, ok, err := s.requireDocuments(c)
	if !ok {
		return err
	}
	d, err := s.opt.Documents.DocumentByID(c.UserContext(), user.ID, c.Params("id"))
	if errors.Is(err, domain.ErrNotFound) {
		return writeProblem(c, fiber.StatusNotFound, "document_not_found", "There is no such document.")
	}
	if err != nil {
		return err
	}
	return c.JSON(toDocumentDTO(d))
}

// deleteDocument removes a document from this machine for good.
func (s *server) deleteDocument(c *fiber.Ctx) error {
	user, ok, err := s.requireDocuments(c)
	if !ok {
		return err
	}
	err = s.opt.Documents.DeleteDocument(c.UserContext(), user.ID, c.Params("id"))
	if errors.Is(err, domain.ErrNotFound) {
		return writeProblem(c, fiber.StatusNotFound, "document_not_found", "There is no such document.")
	}
	if err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}
