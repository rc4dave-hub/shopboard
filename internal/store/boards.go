package store

import (
	"database/sql"
	"errors"
	"time"
)

// Board is one kanban board.
type Board struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Visibility string `json:"visibility"`
	Archived   bool   `json:"archived"`
	Position   int    `json:"position"`
	Revision   int    `json:"revision"`
	CreatedBy  string `json:"createdBy,omitempty"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

// BoardSummary is a row on the home page.
type BoardSummary struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Visibility string `json:"visibility"`
	Archived   bool   `json:"archived"`
	Position   int    `json:"position"`
	ListCount  int    `json:"listCount"`
	CardCount  int    `json:"cardCount"`
	UpdatedAt  string `json:"updatedAt"`
}

// List is a column on a board.
type List struct {
	ID       string `json:"id"`
	BoardID  string `json:"boardId"`
	Title    string `json:"title"`
	Position int    `json:"position"`
	Archived bool   `json:"archived"`
}

// Label is a colored tag defined on a board.
type Label struct {
	ID      string `json:"id"`
	BoardID string `json:"boardId,omitempty"`
	Name    string `json:"name"`
	Color   string `json:"color"`
}

// Member is a person explicitly added to a board.
type Member struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
}

// BoardPayload is everything the board screen needs except the shop roster.
type BoardPayload struct {
	Revision int           `json:"revision"`
	Board    Board         `json:"board"`
	Lists    []List        `json:"lists"`
	Cards    []CardSummary `json:"cards"`
	Labels   []Label       `json:"labels"`
	Members  []Member      `json:"members"`
}

// CreateBoard makes a board owned by userID. Template adds the shop-floor columns.
func (s *Store) CreateBoard(userID, title string, template bool) (Board, error) {
	title, err := requireText(title, "Board name", 200)
	if err != nil {
		return Board{}, err
	}
	var b Board
	err = s.withTx(func(tx *sql.Tx) error {
		pos, err := nextPos(tx, `SELECT COALESCE(MAX(position), -1) + 1 FROM boards WHERE archived = 0`)
		if err != nil {
			return err
		}
		now := nowUTC()
		b = Board{
			ID: newID(), Title: title, Visibility: "shop", Position: pos, Revision: 1,
			CreatedBy: userID, CreatedAt: now, UpdatedAt: now,
		}
		if _, err := tx.Exec(`INSERT INTO boards (id, title, visibility, archived, position, revision, created_by, created_at, updated_at)
			VALUES (?, ?, 'shop', 0, ?, 1, ?, ?, ?)`, b.ID, b.Title, b.Position, userID, now, now); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO board_members (board_id, user_id, role) VALUES (?, ?, 'owner')`, b.ID, userID); err != nil {
			return err
		}
		for _, lab := range defaultLabels {
			if _, err := tx.Exec(`INSERT INTO labels (id, board_id, name, color) VALUES (?, ?, ?, ?)`, newID(), b.ID, lab.Name, lab.Color); err != nil {
				return err
			}
		}
		if template {
			for i, name := range shopLists {
				if _, err := tx.Exec(`INSERT INTO lists (id, board_id, title, position, archived, created_at) VALUES (?, ?, ?, ?, 0, ?)`,
					newID(), b.ID, name, i, now); err != nil {
					return err
				}
			}
		}
		return touchHome(tx)
	})
	return b, err
}

// GetBoard loads one board.
func (s *Store) GetBoard(id string) (Board, error) {
	row := s.db.QueryRow(`SELECT id, title, visibility, archived, position, revision, COALESCE(created_by, ''), created_at, updated_at
		FROM boards WHERE id = ?`, id)
	b, err := scanBoard(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Board{}, notFound("Board not found")
	}
	return b, err
}

func scanBoard(row scanner) (Board, error) {
	var b Board
	var archived int
	err := row.Scan(&b.ID, &b.Title, &b.Visibility, &archived, &b.Position, &b.Revision, &b.CreatedBy, &b.CreatedAt, &b.UpdatedAt)
	b.Archived = archived == 1
	return b, err
}

// CanAccess reports whether user may open the board.
func (s *Store) CanAccess(u User, b Board) (bool, error) {
	if u.IsAdmin || b.Visibility == "shop" || (b.CreatedBy != "" && b.CreatedBy == u.ID) {
		return true, nil
	}
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM board_members WHERE board_id = ? AND user_id = ?`, b.ID, u.ID).Scan(&n)
	return n > 0, err
}

func canSee(u User, b Board, memberOf map[string]bool) bool {
	return u.IsAdmin || b.Visibility == "shop" || (b.CreatedBy != "" && b.CreatedBy == u.ID) || memberOf[b.ID]
}

// UpdateBoard changes the title and/or visibility.
func (s *Store) UpdateBoard(id string, title *string, visibility *string) (Board, error) {
	b, err := s.GetBoard(id)
	if err != nil {
		return Board{}, err
	}
	if title != nil {
		b.Title, err = requireText(*title, "Board name", 200)
		if err != nil {
			return Board{}, err
		}
	}
	if visibility != nil {
		if *visibility != "shop" && *visibility != "members" {
			return Board{}, bad("Visibility must be shop or members")
		}
		b.Visibility = *visibility
	}
	err = s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE boards SET title = ?, visibility = ? WHERE id = ?`, b.Title, b.Visibility, b.ID); err != nil {
			return err
		}
		rev, err := touchBoard(tx, b.ID, true)
		if err != nil {
			return err
		}
		b.Revision = rev
		return nil
	})
	if err != nil {
		return Board{}, err
	}
	return s.GetBoard(id)
}

// SetBoardArchived archives or restores a board.
func (s *Store) SetBoardArchived(id string, archived bool) error {
	return s.withTx(func(tx *sql.Tx) error {
		var cur int
		err := tx.QueryRow(`SELECT archived FROM boards WHERE id = ?`, id).Scan(&cur)
		if errors.Is(err, sql.ErrNoRows) {
			return notFound("Board not found")
		}
		if err != nil {
			return err
		}
		posUpdate := ""
		args := []any{bint(archived), id}
		if !archived {
			pos, err := nextPos(tx, `SELECT COALESCE(MAX(position), -1) + 1 FROM boards WHERE archived = 0`)
			if err != nil {
				return err
			}
			posUpdate = ", position = ?"
			args = []any{bint(archived), pos, id}
		}
		q := `UPDATE boards SET archived = ?` + posUpdate + ` WHERE id = ?`
		if _, err := tx.Exec(q, args...); err != nil {
			return err
		}
		_, err = touchBoard(tx, id, true)
		return err
	})
}

// DeleteBoard permanently removes an archived board and returns attachment ids to unlink.
func (s *Store) DeleteBoard(id string) ([]string, error) {
	var ids []string
	err := s.withTx(func(tx *sql.Tx) error {
		var archived int
		err := tx.QueryRow(`SELECT archived FROM boards WHERE id = ?`, id).Scan(&archived)
		if errors.Is(err, sql.ErrNoRows) {
			return notFound("Board not found")
		}
		if err != nil {
			return err
		}
		if archived == 0 {
			return bad("Archive the board before deleting it")
		}
		ids, err = attachmentIDs(tx, `SELECT a.id FROM attachments a JOIN cards c ON c.id = a.card_id WHERE c.board_id = ?`, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM boards WHERE id = ?`, id); err != nil {
			return err
		}
		return touchHome(tx)
	})
	return ids, err
}

// ReorderBoards sets the home order. ids must be exactly the active boards this person can see.
func (s *Store) ReorderBoards(actor User, ids []string) error {
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			return bad("Duplicate board in reorder")
		}
		seen[id] = true
	}
	return s.withTx(func(tx *sql.Tx) error {
		visible, err := visibleBoardIDs(tx, actor, false)
		if err != nil {
			return err
		}
		if !sameSet(visible, ids) {
			return conflict("The board list changed. Refresh and try again.")
		}
		for i, id := range ids {
			if _, err := tx.Exec(`UPDATE boards SET position = ? WHERE id = ?`, i, id); err != nil {
				return err
			}
		}
		return touchHome(tx)
	})
}

func memberSet(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, userID string) (map[string]bool, error) {
	mrows, err := q.Query(`SELECT board_id FROM board_members WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	memberIDs, err := scanIDs(mrows)
	if err != nil {
		return nil, err
	}
	memberOf := map[string]bool{}
	for _, id := range memberIDs {
		memberOf[id] = true
	}
	return memberOf, nil
}

func visibleBoardIDs(tx *sql.Tx, actor User, archived bool) ([]string, error) {
	memberOf, err := memberSet(tx, actor.ID)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(`SELECT id, title, visibility, archived, position, revision, COALESCE(created_by, ''), created_at, updated_at FROM boards`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		b, err := scanBoard(rows)
		if err != nil {
			return nil, err
		}
		if b.Archived != archived {
			continue
		}
		if canSee(actor, b, memberOf) {
			ids = append(ids, b.ID)
		}
	}
	if ids == nil {
		ids = []string{}
	}
	return ids, rows.Err()
}

// ListBoards returns active and archived boards the user can see, plus the home revision.
func (s *Store) ListBoards(actor User) (int, []BoardSummary, []BoardSummary, error) {
	rev, err := s.HomeRevision()
	if err != nil {
		return 0, nil, nil, err
	}
	memberOf, err := memberSet(s.db, actor.ID)
	if err != nil {
		return 0, nil, nil, err
	}
	rows, err := s.db.Query(`SELECT b.id, b.title, b.visibility, b.archived, b.position, b.revision,
		COALESCE(b.created_by, ''), b.created_at, b.updated_at,
		(SELECT COUNT(*) FROM lists l WHERE l.board_id = b.id AND l.archived = 0),
		(SELECT COUNT(*) FROM cards c JOIN lists l ON l.id = c.list_id WHERE c.board_id = b.id AND c.archived = 0 AND l.archived = 0)
		FROM boards b ORDER BY b.position ASC, b.title COLLATE NOCASE ASC`)
	if err != nil {
		return 0, nil, nil, err
	}
	defer rows.Close()
	active, archived := []BoardSummary{}, []BoardSummary{}
	for rows.Next() {
		var b Board
		var sum BoardSummary
		var arch int
		if err := rows.Scan(&b.ID, &b.Title, &b.Visibility, &arch, &b.Position, &b.Revision, &b.CreatedBy, &b.CreatedAt, &b.UpdatedAt, &sum.ListCount, &sum.CardCount); err != nil {
			return 0, nil, nil, err
		}
		b.Archived = arch == 1
		if !canSee(actor, b, memberOf) {
			continue
		}
		sum.ID = b.ID
		sum.Title = b.Title
		sum.Visibility = b.Visibility
		sum.Archived = b.Archived
		sum.Position = b.Position
		sum.UpdatedAt = b.UpdatedAt
		if b.Archived {
			archived = append(archived, sum)
		} else {
			active = append(active, sum)
		}
	}
	return rev, active, archived, rows.Err()
}

// AddBoardMember adds a person to a board.
func (s *Store) AddBoardMember(boardID, userID string) error {
	u, err := s.getUser(userID)
	if err != nil {
		return err
	}
	if u.Disabled {
		return bad("That person is disabled")
	}
	if _, err := s.GetBoard(boardID); err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT OR IGNORE INTO board_members (board_id, user_id, role) VALUES (?, ?, 'member')`, boardID, userID)
	if err != nil {
		return err
	}
	return s.withTx(func(tx *sql.Tx) error {
		_, err := touchBoard(tx, boardID, true)
		return err
	})
}

// RemoveBoardMember removes a person. The creator keeps access through created_by.
func (s *Store) RemoveBoardMember(boardID, userID string) error {
	res, err := s.db.Exec(`DELETE FROM board_members WHERE board_id = ? AND user_id = ? AND role != 'owner'`, boardID, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		var role string
		err := s.db.QueryRow(`SELECT role FROM board_members WHERE board_id = ? AND user_id = ?`, boardID, userID).Scan(&role)
		if err == nil && role == "owner" {
			return bad("The board owner stays on the board")
		}
	}
	return s.withTx(func(tx *sql.Tx) error {
		_, err := touchBoard(tx, boardID, true)
		return err
	})
}

// CreateList adds a column at the end of the board.
func (s *Store) CreateList(boardID, title string) (List, int, error) {
	title, err := requireText(title, "List name", 200)
	if err != nil {
		return List{}, 0, err
	}
	var l List
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		var archived int
		err := tx.QueryRow(`SELECT archived FROM boards WHERE id = ?`, boardID).Scan(&archived)
		if errors.Is(err, sql.ErrNoRows) {
			return notFound("Board not found")
		}
		if err != nil {
			return err
		}
		pos, err := nextPos(tx, `SELECT COALESCE(MAX(position), -1) + 1 FROM lists WHERE board_id = ? AND archived = 0`, boardID)
		if err != nil {
			return err
		}
		l = List{ID: newID(), BoardID: boardID, Title: title, Position: pos}
		if _, err := tx.Exec(`INSERT INTO lists (id, board_id, title, position, archived, created_at) VALUES (?, ?, ?, ?, 0, ?)`,
			l.ID, boardID, title, pos, nowUTC()); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, true)
		return err
	})
	return l, rev, err
}

// GetList loads a list.
func (s *Store) GetList(id string) (List, error) {
	var l List
	var archived int
	err := s.db.QueryRow(`SELECT id, board_id, title, position, archived FROM lists WHERE id = ?`, id).
		Scan(&l.ID, &l.BoardID, &l.Title, &l.Position, &archived)
	if errors.Is(err, sql.ErrNoRows) {
		return List{}, notFound("List not found")
	}
	l.Archived = archived == 1
	return l, err
}

// RenameList changes a column title.
func (s *Store) RenameList(id, title string) (List, int, error) {
	title, err := requireText(title, "List name", 200)
	if err != nil {
		return List{}, 0, err
	}
	l, err := s.GetList(id)
	if err != nil {
		return List{}, 0, err
	}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE lists SET title = ? WHERE id = ?`, title, id); err != nil {
			return err
		}
		rev, err = touchBoard(tx, l.BoardID, false)
		return err
	})
	l.Title = title
	return l, rev, err
}

// SetListArchived archives or restores a list.
func (s *Store) SetListArchived(id string, archived bool) (int, error) {
	l, err := s.GetList(id)
	if err != nil {
		return 0, err
	}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		if archived {
			if _, err := tx.Exec(`UPDATE lists SET archived = 1 WHERE id = ?`, id); err != nil {
				return err
			}
		} else {
			pos, err := nextPos(tx, `SELECT COALESCE(MAX(position), -1) + 1 FROM lists WHERE board_id = ? AND archived = 0`, l.BoardID)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE lists SET archived = 0, position = ? WHERE id = ?`, pos, id); err != nil {
				return err
			}
		}
		rev, err = touchBoard(tx, l.BoardID, true)
		return err
	})
	return rev, err
}

// DeleteList permanently removes an archived list and returns attachment ids.
func (s *Store) DeleteList(id string) ([]string, int, error) {
	l, err := s.GetList(id)
	if err != nil {
		return nil, 0, err
	}
	if !l.Archived {
		return nil, 0, bad("Archive the list before deleting it")
	}
	var ids []string
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		ids, err = attachmentIDs(tx, `SELECT a.id FROM attachments a JOIN cards c ON c.id = a.card_id WHERE c.list_id = ?`, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM lists WHERE id = ?`, id); err != nil {
			return err
		}
		rev, err = touchBoard(tx, l.BoardID, true)
		return err
	})
	return ids, rev, err
}

// ReorderLists sets column order. ids must be exactly the active lists on the board.
func (s *Store) ReorderLists(boardID string, ids []string) (int, error) {
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			return 0, bad("Duplicate list in reorder")
		}
		seen[id] = true
	}
	var rev int
	err := s.withTx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT id FROM lists WHERE board_id = ? AND archived = 0 ORDER BY position, id`, boardID)
		if err != nil {
			return err
		}
		existing, err := scanIDs(rows)
		if err != nil {
			return err
		}
		if !sameSet(existing, ids) {
			return conflict("This board changed. Refresh and try again.")
		}
		for i, id := range ids {
			if _, err := tx.Exec(`UPDATE lists SET position = ? WHERE id = ? AND board_id = ?`, i, id, boardID); err != nil {
				return err
			}
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return rev, err
}

// LoadBoard returns the full working set for a board screen.
func (s *Store) LoadBoard(boardID string) (BoardPayload, error) {
	b, err := s.GetBoard(boardID)
	if err != nil {
		return BoardPayload{}, err
	}
	p := BoardPayload{Revision: b.Revision, Board: b, Lists: []List{}, Cards: []CardSummary{}, Labels: []Label{}, Members: []Member{}}
	lrows, err := s.db.Query(`SELECT id, board_id, title, position, archived FROM lists WHERE board_id = ? ORDER BY position, id`, boardID)
	if err != nil {
		return BoardPayload{}, err
	}
	defer lrows.Close()
	for lrows.Next() {
		var l List
		var arch int
		if err := lrows.Scan(&l.ID, &l.BoardID, &l.Title, &l.Position, &arch); err != nil {
			return BoardPayload{}, err
		}
		l.Archived = arch == 1
		p.Lists = append(p.Lists, l)
	}
	if err := lrows.Err(); err != nil {
		return BoardPayload{}, err
	}

	crows, err := s.db.Query(`SELECT id, board_id, list_id, title, description, COALESCE(due_at, ''), position, archived, updated_at
		FROM cards WHERE board_id = ? ORDER BY position, id`, boardID)
	if err != nil {
		return BoardPayload{}, err
	}
	defer crows.Close()
	byID := map[string]*CardSummary{}
	for crows.Next() {
		var c CardSummary
		var arch int
		if err := crows.Scan(&c.ID, &c.BoardID, &c.ListID, &c.Title, &c.Description, &c.DueAt, &c.Position, &arch, &c.UpdatedAt); err != nil {
			return BoardPayload{}, err
		}
		c.Archived = arch == 1
		c.Labels = []Label{}
		c.MemberIDs = []string{}
		p.Cards = append(p.Cards, c)
	}
	if err := crows.Err(); err != nil {
		return BoardPayload{}, err
	}
	for i := range p.Cards {
		byID[p.Cards[i].ID] = &p.Cards[i]
	}

	if err := s.fillCardExtras(boardID, byID); err != nil {
		return BoardPayload{}, err
	}

	labRows, err := s.db.Query(`SELECT id, board_id, name, color FROM labels WHERE board_id = ? ORDER BY name COLLATE NOCASE, id`, boardID)
	if err != nil {
		return BoardPayload{}, err
	}
	defer labRows.Close()
	for labRows.Next() {
		var l Label
		if err := labRows.Scan(&l.ID, &l.BoardID, &l.Name, &l.Color); err != nil {
			return BoardPayload{}, err
		}
		p.Labels = append(p.Labels, l)
	}
	if err := labRows.Err(); err != nil {
		return BoardPayload{}, err
	}

	mrows, err := s.db.Query(`SELECT u.id, u.username, u.display_name, bm.role
		FROM board_members bm JOIN users u ON u.id = bm.user_id
		WHERE bm.board_id = ? ORDER BY u.display_name COLLATE NOCASE`, boardID)
	if err != nil {
		return BoardPayload{}, err
	}
	defer mrows.Close()
	for mrows.Next() {
		var m Member
		if err := mrows.Scan(&m.ID, &m.Username, &m.DisplayName, &m.Role); err != nil {
			return BoardPayload{}, err
		}
		p.Members = append(p.Members, m)
	}
	return p, mrows.Err()
}

func (s *Store) fillCardExtras(boardID string, byID map[string]*CardSummary) error {
	rows, err := s.db.Query(`SELECT cl.card_id, l.id, l.name, l.color
		FROM card_labels cl JOIN labels l ON l.id = cl.label_id
		WHERE l.board_id = ? ORDER BY l.name COLLATE NOCASE, l.id`, boardID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cardID string
		var l Label
		if err := rows.Scan(&cardID, &l.ID, &l.Name, &l.Color); err != nil {
			return err
		}
		if c := byID[cardID]; c != nil {
			c.Labels = append(c.Labels, l)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	mrows, err := s.db.Query(`SELECT cm.card_id, cm.user_id FROM card_members cm
		JOIN cards c ON c.id = cm.card_id WHERE c.board_id = ? ORDER BY cm.user_id`, boardID)
	if err != nil {
		return err
	}
	defer mrows.Close()
	for mrows.Next() {
		var cardID, userID string
		if err := mrows.Scan(&cardID, &userID); err != nil {
			return err
		}
		if c := byID[cardID]; c != nil {
			c.MemberIDs = append(c.MemberIDs, userID)
		}
	}
	if err := mrows.Err(); err != nil {
		return err
	}

	prows, err := s.db.Query(`SELECT c.id, COUNT(i.id), COALESCE(SUM(CASE WHEN i.done = 1 THEN 1 ELSE 0 END), 0)
		FROM cards c
		JOIN checklists cl ON cl.card_id = c.id
		LEFT JOIN checklist_items i ON i.checklist_id = cl.id
		WHERE c.board_id = ?
		GROUP BY c.id`, boardID)
	if err != nil {
		return err
	}
	defer prows.Close()
	for prows.Next() {
		var id string
		var total, done int
		if err := prows.Scan(&id, &total, &done); err != nil {
			return err
		}
		if c := byID[id]; c != nil {
			c.CheckTotal = total
			c.CheckDone = done
		}
	}
	if err := prows.Err(); err != nil {
		return err
	}

	if err := s.fillCounts(boardID, byID, `SELECT c.card_id, COUNT(*) FROM comments c JOIN cards cd ON cd.id = c.card_id WHERE cd.board_id = ? GROUP BY c.card_id`, true); err != nil {
		return err
	}
	return s.fillCounts(boardID, byID, `SELECT a.card_id, COUNT(*) FROM attachments a JOIN cards cd ON cd.id = a.card_id WHERE cd.board_id = ? GROUP BY a.card_id`, false)
}

func (s *Store) fillCounts(boardID string, byID map[string]*CardSummary, query string, comments bool) error {
	rows, err := s.db.Query(query, boardID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return err
		}
		if c := byID[id]; c != nil {
			if comments {
				c.CommentCount = n
			} else {
				c.AttachmentCount = n
			}
		}
	}
	return rows.Err()
}

// SearchCards filters the cards that are still on the working board.
func (s *Store) SearchCards(boardID string, q SearchQuery, today time.Time) ([]CardSummary, error) {
	if !ValidDue(q.Due) {
		return nil, bad("Unknown due filter")
	}
	p, err := s.LoadBoard(boardID)
	if err != nil {
		return nil, err
	}
	archivedList := map[string]bool{}
	for _, l := range p.Lists {
		if l.Archived {
			archivedList[l.ID] = true
		}
	}
	out := []CardSummary{}
	for _, c := range p.Cards {
		if c.Archived || archivedList[c.ListID] {
			continue
		}
		if CardMatches(c, q, today) {
			out = append(out, c)
		}
	}
	return out, nil
}
