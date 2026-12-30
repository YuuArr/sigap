// Package tickets is the helpdesk: tickets, their comments and their history.
package tickets

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	StatusNew  = "baru"
	StatusDone = "selesai"
	// StatusOpen is a list filter, not a status: every ticket not yet done.
	StatusOpen   = "terbuka"
	roleEmployee = "karyawan"

	defaultPriority = "sedang"

	minTitle    = 5
	maxTitle    = 120
	maxBody     = 5000
	maxCategory = 50
	PageSize    = 25
)

var (
	statuses   = []string{StatusNew, "dikerjakan", "menunggu", StatusDone}
	priorities = []string{"rendah", defaultPriority, "tinggi", "kritis"}
	staffRoles = []string{"teknisi", "admin"}
)

// ErrNotFound also covers tickets the user may not see, so that answers never
// confirm which IDs exist.
var (
	ErrNotFound  = errors.New("ticket not found")
	ErrForbidden = errors.New("only teknisi and admin may change a ticket")
)

// ValidationError is bad input; its text is shown to the user.
type ValidationError string

func (e ValidationError) Error() string { return string(e) }

type Ticket struct {
	ID            int64      `json:"id"`
	Number        int64      `json:"number"`
	Title         string     `json:"title"`
	Body          string     `json:"body"`
	Status        string     `json:"status"`
	Priority      string     `json:"priority"`
	Category      string     `json:"category"`
	RequesterID   int64      `json:"requesterId"`
	RequesterName string     `json:"requesterName"`
	AssigneeID    *int64     `json:"assigneeId"`
	AssigneeName  *string    `json:"assigneeName"`
	DeviceID      *int64     `json:"deviceId"`
	DeviceAlias   *string    `json:"deviceAlias"`
	IsDemo        bool       `json:"isDemo"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	ClosedAt      *time.Time `json:"closedAt"`
}

type Comment struct {
	ID         int64     `json:"id"`
	TicketID   int64     `json:"ticketId"`
	AuthorID   int64     `json:"authorId"`
	AuthorName string    `json:"authorName"`
	AuthorRole string    `json:"authorRole"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"createdAt"`
}

// Event is one entry of a ticket's history. Kind is created, updated or comment.
type Event struct {
	ID        int64           `json:"id"`
	ActorID   *int64          `json:"actorId"`
	ActorName *string         `json:"actorName"`
	Kind      string          `json:"kind"`
	Data      json.RawMessage `json:"data"`
	At        time.Time       `json:"at"`
}

type Detail struct {
	Ticket   Ticket    `json:"ticket"`
	Comments []Comment `json:"comments"`
	Events   []Event   `json:"events"`
}

type Page struct {
	Tickets  []Ticket `json:"tickets"`
	Total    int      `json:"total"`
	Page     int      `json:"page"`
	PageSize int      `json:"pageSize"`
}

type NewTicket struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	Priority string `json:"priority"`
	Category string `json:"category"`
	DeviceID *int64 `json:"deviceId"`
}

// Filter narrows a list; zero values do not filter and Page 0 means the first.
type Filter struct {
	Status   string
	Priority string
	Assignee int64
	DeviceID int64
	Query    string
	Page     int
}

// Patch changes the fields that are set. SetAssignee with a nil AssigneeID
// removes the assignee.
type Patch struct {
	Status      *string
	Priority    *string
	SetAssignee bool
	AssigneeID  *int64
}

// clean trims s and requires min to max characters the database can store.
func clean(field, s string, min, max int) (string, error) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if n < min || n > max || !storable(s) {
		return "", ValidationError(fmt.Sprintf("%s harus %d sampai %d karakter.", field, min, max))
	}
	return s, nil
}

// storable reports whether PostgreSQL accepts s as text.
func storable(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

func checkStatus(s string) error {
	if !slices.Contains(statuses, s) {
		return ValidationError("Status tidak dikenal.")
	}
	return nil
}

func checkPriority(s string) error {
	if !slices.Contains(priorities, s) {
		return ValidationError("Prioritas tidak dikenal.")
	}
	return nil
}
