package auth

import (
	"net/http"

	"github.com/jackc/pgx/v5"
)

// staffMember is a user a ticket may be assigned to.
type staffMember struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

// staff lists the teknisi and admin of the caller's kind: demo or real.
func (h *Handler) staff(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	rows, err := h.pool.Query(r.Context(),
		`SELECT id, name, role FROM users WHERE role IN ('teknisi', 'admin') AND is_demo = $1 ORDER BY name, id`,
		u.IsDemo)
	if err != nil {
		serverError(w, err)
		return
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[staffMember])
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}
