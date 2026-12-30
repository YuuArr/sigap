package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/YuuArr/meja-bantu/internal/audit"
	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store reads and writes tickets on behalf of a signed-in user. Every method
// sees only what that user may see: demo accounts only demo tickets, real
// accounts only real ones, and a karyawan only their own.
type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// querier is satisfied by *pgxpool.Pool and pgx.Tx.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

const (
	ticketColumns = `t.id, t.number, t.title, t.body, t.status, t.priority, t.category,
		t.requester_id, req.name, t.assignee_id, asg.name, t.device_id, d.alias,
		t.is_demo, t.created_at, t.updated_at, t.closed_at`
	ticketFrom = ` FROM tickets t
		JOIN users req ON req.id = t.requester_id
		LEFT JOIN users asg ON asg.id = t.assignee_id
		LEFT JOIN devices d ON d.id = t.device_id`
)

func scanTicket(row pgx.Row) (Ticket, error) {
	var t Ticket
	err := row.Scan(&t.ID, &t.Number, &t.Title, &t.Body, &t.Status, &t.Priority, &t.Category,
		&t.RequesterID, &t.RequesterName, &t.AssigneeID, &t.AssigneeName, &t.DeviceID, &t.DeviceAlias,
		&t.IsDemo, &t.CreatedAt, &t.UpdatedAt, &t.ClosedAt)
	return t, err
}

// scope is the WHERE clause that limits tickets to what u may see.
func scope(u auth.User) (where string, args []any) {
	where, args = ` WHERE t.is_demo = $1`, []any{u.IsDemo}
	if u.Role == roleEmployee {
		where += ` AND t.requester_id = $2`
		args = append(args, u.ID)
	}
	return where, args
}

// find returns one ticket within u's scope. lock may be "" or a FOR UPDATE clause.
func find(ctx context.Context, q querier, u auth.User, id int64, lock string) (Ticket, error) {
	where, args := scope(u)
	args = append(args, id)
	t, err := scanTicket(q.QueryRow(ctx,
		`SELECT `+ticketColumns+ticketFrom+where+fmt.Sprintf(` AND t.id = $%d`, len(args))+lock, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return Ticket{}, ErrNotFound
	}
	if err != nil {
		return Ticket{}, fmt.Errorf("find ticket %d: %w", id, err)
	}
	return t, nil
}

// record writes the history and audit entries of one change.
func record(ctx context.Context, tx pgx.Tx, actor auth.User, ticketID int64, kind, action string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode ticket event: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO ticket_events (ticket_id, actor_id, kind, data) VALUES ($1, $2, $3, $4)`,
		ticketID, actor.ID, kind, string(raw)); err != nil {
		return fmt.Errorf("insert ticket event: %w", err)
	}
	return audit.Log(ctx, tx, &audit.Actor{ID: actor.ID, IsDemo: actor.IsDemo}, action, "ticket:"+strconv.FormatInt(ticketID, 10), data)
}

// Create opens a ticket with u as requester. A karyawan's ticket without a
// device is linked to the device they own, if any.
func (s *Store) Create(ctx context.Context, u auth.User, in NewTicket) (Ticket, error) {
	title, err := clean("Judul", in.Title, minTitle, maxTitle)
	if err != nil {
		return Ticket{}, err
	}
	body, err := clean("Deskripsi", in.Body, 0, maxBody)
	if err != nil {
		return Ticket{}, err
	}
	category, err := clean("Kategori", in.Category, 0, maxCategory)
	if err != nil {
		return Ticket{}, err
	}
	priority := in.Priority
	if priority == "" {
		priority = defaultPriority
	}
	if err := checkPriority(priority); err != nil {
		return Ticket{}, err
	}

	var t Ticket
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		deviceID, err := deviceFor(ctx, tx, u, in.DeviceID)
		if err != nil {
			return err
		}
		var id int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO tickets (title, body, priority, category, requester_id, device_id, is_demo)
			 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			title, body, priority, category, u.ID, deviceID, u.IsDemo).Scan(&id); err != nil {
			return fmt.Errorf("insert ticket: %w", err)
		}
		data := map[string]any{"status": StatusNew, "priority": priority, "deviceId": deviceID}
		if err := record(ctx, tx, u, id, "created", "ticket.create", data); err != nil {
			return err
		}
		t, err = find(ctx, tx, u, id, "")
		return err
	})
	return t, err
}

// deviceFor checks the requested device, or picks a karyawan's own when none is
// requested. A karyawan may link only their own; demo users only simulated ones.
func deviceFor(ctx context.Context, tx pgx.Tx, u auth.User, requested *int64) (*int64, error) {
	employee := u.Role == roleEmployee
	if requested == nil && !employee {
		return nil, nil
	}
	var id int64
	err := tx.QueryRow(ctx,
		`SELECT id FROM devices
		 WHERE ($1::bigint IS NULL OR id = $1)
		   AND (NOT $2 OR owner_user_id = $3)
		   AND (NOT $4 OR is_simulated)
		 ORDER BY last_seen_at DESC NULLS LAST, id LIMIT 1`,
		requested, employee, u.ID, u.IsDemo).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		if requested == nil {
			return nil, nil
		}
		return nil, ValidationError("Perangkat tidak ditemukan.")
	}
	if err != nil {
		return nil, fmt.Errorf("find device: %w", err)
	}
	return &id, nil
}

// List returns one page of tickets, the most recently updated first.
func (s *Store) List(ctx context.Context, u auth.User, f Filter) (Page, error) {
	page := Page{Tickets: []Ticket{}, Page: max(f.Page, 1), PageSize: PageSize}
	where, args := scope(u)
	add := func(condition string, value any) {
		args = append(args, value)
		where += fmt.Sprintf(" AND "+condition, len(args))
	}
	if f.Status == StatusOpen {
		add("t.status <> $%d", StatusDone)
	} else if f.Status != "" {
		if err := checkStatus(f.Status); err != nil {
			return page, err
		}
		add("t.status = $%d", f.Status)
	}
	if f.Priority != "" {
		if err := checkPriority(f.Priority); err != nil {
			return page, err
		}
		add("t.priority = $%d", f.Priority)
	}
	if f.Assignee != 0 {
		add("t.assignee_id = $%d", f.Assignee)
	}
	if f.DeviceID != 0 {
		add("t.device_id = $%d", f.DeviceID)
	}
	if f.Query != "" {
		if !storable(f.Query) {
			return page, ValidationError("Kata pencarian tidak valid.")
		}
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Query)
		add("t.title ILIKE $%d", "%"+escaped+"%")
	}

	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM tickets t`+where, args...).Scan(&page.Total); err != nil {
		return page, fmt.Errorf("count tickets: %w", err)
	}
	args = append(args, PageSize, (page.Page-1)*PageSize)
	rows, err := s.pool.Query(ctx, `SELECT `+ticketColumns+ticketFrom+where+
		fmt.Sprintf(` ORDER BY t.updated_at DESC, t.id DESC LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return page, fmt.Errorf("list tickets: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		t, err := scanTicket(rows)
		if err != nil {
			return page, fmt.Errorf("scan ticket: %w", err)
		}
		page.Tickets = append(page.Tickets, t)
	}
	if err := rows.Err(); err != nil {
		return page, fmt.Errorf("list tickets: %w", err)
	}
	return page, nil
}

// Get returns a ticket with its comments and history, oldest first.
func (s *Store) Get(ctx context.Context, u auth.User, id int64) (Detail, error) {
	t, err := find(ctx, s.pool, u, id, "")
	if err != nil {
		return Detail{}, err
	}
	d := Detail{Ticket: t}

	d.Comments, err = collect[Comment](ctx, s.pool,
		`SELECT c.id, c.ticket_id, c.author_id, u.name, u.role, c.body, c.created_at
		 FROM ticket_comments c JOIN users u ON u.id = c.author_id
		 WHERE c.ticket_id = $1 ORDER BY c.id`, id)
	if err != nil {
		return Detail{}, fmt.Errorf("list comments: %w", err)
	}
	d.Events, err = collect[Event](ctx, s.pool,
		`SELECT e.id, e.actor_id, u.name, e.kind, e.data, e.at
		 FROM ticket_events e LEFT JOIN users u ON u.id = e.actor_id
		 WHERE e.ticket_id = $1 ORDER BY e.id`, id)
	if err != nil {
		return Detail{}, fmt.Errorf("list events: %w", err)
	}
	return d, nil
}

// collect maps columns to the fields of T by position. The result is never nil,
// so it encodes as a JSON array.
func collect[T any](ctx context.Context, q querier, sql string, args ...any) ([]T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[T])
}

// change is one field's old and new value in the history.
type change struct {
	From any `json:"from"`
	To   any `json:"to"`
}

// Update applies p; only teknisi and admin may. changed is false, and nothing is
// written, when the ticket already has the requested values.
func (s *Store) Update(ctx context.Context, u auth.User, id int64, p Patch) (t Ticket, changed bool, err error) {
	if !slices.Contains(staffRoles, u.Role) {
		return Ticket{}, false, ErrForbidden
	}
	if p.Status == nil && p.Priority == nil && !p.SetAssignee {
		return Ticket{}, false, ValidationError("Tidak ada yang diubah.")
	}
	if p.Status != nil {
		if err := checkStatus(*p.Status); err != nil {
			return Ticket{}, false, err
		}
	}
	if p.Priority != nil {
		if err := checkPriority(*p.Priority); err != nil {
			return Ticket{}, false, err
		}
	}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		old, err := find(ctx, tx, u, id, " FOR UPDATE OF t")
		if err != nil {
			return err
		}
		next := old
		changes := map[string]change{}
		if p.Status != nil && *p.Status != old.Status {
			next.Status = *p.Status
			changes["status"] = change{old.Status, next.Status}
		}
		if p.Priority != nil && *p.Priority != old.Priority {
			next.Priority = *p.Priority
			changes["priority"] = change{old.Priority, next.Priority}
		}
		if p.SetAssignee && !sameID(p.AssigneeID, old.AssigneeID) {
			if err := checkAssignee(ctx, tx, u, p.AssigneeID); err != nil {
				return err
			}
			next.AssigneeID = p.AssigneeID
			changes["assigneeId"] = change{old.AssigneeID, next.AssigneeID}
		}
		if len(changes) == 0 {
			t = old
			return nil
		}

		// closed_at is set on entering selesai, kept while there, cleared on leaving.
		if _, err := tx.Exec(ctx,
			`UPDATE tickets SET status = $2, priority = $3, assignee_id = $4, updated_at = now(),
			   closed_at = CASE WHEN $2 = 'selesai' THEN COALESCE(closed_at, now()) END
			 WHERE id = $1`,
			id, next.Status, next.Priority, next.AssigneeID); err != nil {
			return fmt.Errorf("update ticket %d: %w", id, err)
		}
		if err := record(ctx, tx, u, id, "updated", "ticket.update", changes); err != nil {
			return err
		}
		changed = true
		t, err = find(ctx, tx, u, id, "")
		return err
	})
	if err != nil {
		return Ticket{}, false, err
	}
	return t, changed, nil
}

func sameID(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// checkAssignee accepts nil (nobody) or a teknisi or admin of u's own world.
func checkAssignee(ctx context.Context, tx pgx.Tx, u auth.User, id *int64) error {
	if id == nil {
		return nil
	}
	var ok bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND role = ANY($2) AND is_demo = $3)`,
		*id, staffRoles, u.IsDemo).Scan(&ok); err != nil {
		return fmt.Errorf("find assignee: %w", err)
	}
	if !ok {
		return ValidationError("Penanggung jawab harus teknisi atau admin.")
	}
	return nil
}

// AddComment adds a comment and returns it with the ticket it touched.
func (s *Store) AddComment(ctx context.Context, u auth.User, ticketID int64, body string) (c Comment, t Ticket, err error) {
	body, err = clean("Komentar", body, 1, maxBody)
	if err != nil {
		return Comment{}, Ticket{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := find(ctx, tx, u, ticketID, " FOR UPDATE OF t"); err != nil {
			return err
		}
		c = Comment{TicketID: ticketID, AuthorID: u.ID, AuthorName: u.Name, AuthorRole: u.Role, Body: body}
		if err := tx.QueryRow(ctx,
			`INSERT INTO ticket_comments (ticket_id, author_id, body) VALUES ($1, $2, $3) RETURNING id, created_at`,
			ticketID, u.ID, body).Scan(&c.ID, &c.CreatedAt); err != nil {
			return fmt.Errorf("insert comment: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE tickets SET updated_at = now() WHERE id = $1`, ticketID); err != nil {
			return fmt.Errorf("touch ticket %d: %w", ticketID, err)
		}
		if err := record(ctx, tx, u, ticketID, "comment", "ticket.comment", map[string]int64{"commentId": c.ID}); err != nil {
			return err
		}
		t, err = find(ctx, tx, u, ticketID, "")
		return err
	})
	if err != nil {
		return Comment{}, Ticket{}, err
	}
	return c, t, nil
}
