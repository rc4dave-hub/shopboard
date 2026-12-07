package store

import (
	"database/sql"
	"errors"
)

// CardSummary is a card as shown on the board.
type CardSummary struct {
	ID              string   `json:"id"`
	BoardID         string   `json:"boardId"`
	ListID          string   `json:"listId"`
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	DueAt           string   `json:"dueAt"`
	Position        int      `json:"position"`
	Archived        bool     `json:"archived"`
	Labels          []Label  `json:"labels"`
	MemberIDs       []string `json:"memberIds"`
	CheckDone       int      `json:"checkDone"`
	CheckTotal      int      `json:"checkTotal"`
	CommentCount    int      `json:"commentCount"`
	AttachmentCount int      `json:"attachmentCount"`
	UpdatedAt       string   `json:"updatedAt"`
}

// Checklist is a punch list on a card.
type Checklist struct {
	ID       string      `json:"id"`
	Title    string      `json:"title"`
	Position int         `json:"position"`
	Items    []CheckItem `json:"items"`
}

// CheckItem is one line in a checklist.
type CheckItem struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Done     bool   `json:"done"`
	Position int    `json:"position"`
}

// Comment is a note on a card.
type Comment struct {
	ID        string      `json:"id"`
	Body      string      `json:"body"`
	CreatedAt string      `json:"createdAt"`
	UserID    string      `json:"-"`
	User      *UserPublic `json:"user"`
}

// UserPublic is a name shown next to a comment or assignment.
type UserPublic struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
}

// Attachment is file metadata. Bytes live under the data directory.
type Attachment struct {
	ID        string `json:"id"`
	CardID    string `json:"cardId"`
	Filename  string `json:"filename"`
	Mime      string `json:"mime"`
	Size      int64  `json:"size"`
	CreatedBy string `json:"createdBy,omitempty"`
	CreatedAt string `json:"createdAt"`
	BoardID   string `json:"-"`
}

// CardDetail is the card dialog.
type CardDetail struct {
	Card        CardSummary  `json:"card"`
	Checklists  []Checklist  `json:"checklists"`
	Comments    []Comment    `json:"comments"`
	Attachments []Attachment `json:"attachments"`
	Revision    int          `json:"revision"`
}

// CreateCard appends a card to a list.
func (s *Store) CreateCard(listID, title, userID string) (CardSummary, int, error) {
	title, err := requireText(title, "Card title", 500)
	if err != nil {
		return CardSummary{}, 0, err
	}
	var c CardSummary
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		var boardID string
		var listArchived int
		err := tx.QueryRow(`SELECT board_id, archived FROM lists WHERE id = ?`, listID).Scan(&boardID, &listArchived)
		if errors.Is(err, sql.ErrNoRows) {
			return notFound("List not found")
		}
		if err != nil {
			return err
		}
		if listArchived == 1 {
			return bad("That list is archived")
		}
		pos, err := nextPos(tx, `SELECT COALESCE(MAX(position), -1) + 1 FROM cards WHERE list_id = ? AND archived = 0`, listID)
		if err != nil {
			return err
		}
		now := nowUTC()
		c = CardSummary{
			ID: newID(), BoardID: boardID, ListID: listID, Title: title, Position: pos, UpdatedAt: now,
			Labels: []Label{}, MemberIDs: []string{},
		}
		if _, err := tx.Exec(`INSERT INTO cards (id, board_id, list_id, title, description, position, archived, created_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, '', ?, 0, ?, ?, ?)`, c.ID, boardID, listID, title, pos, userID, now, now); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, true)
		return err
	})
	return c, rev, err
}

// GetCard loads the dialog payload.
func (s *Store) GetCard(id string) (CardDetail, error) {
	var d CardDetail
	var arch int
	err := s.db.QueryRow(`SELECT id, board_id, list_id, title, description, COALESCE(due_at, ''), position, archived, COALESCE(created_by, ''), created_at, updated_at
		FROM cards WHERE id = ?`, id).Scan(&d.Card.ID, &d.Card.BoardID, &d.Card.ListID, &d.Card.Title, &d.Card.Description, &d.Card.DueAt, &d.Card.Position, &arch, new(string), new(string), &d.Card.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return CardDetail{}, notFound("Card not found")
	}
	if err != nil {
		return CardDetail{}, err
	}
	d.Card.Archived = arch == 1
	d.Card.Labels = []Label{}
	d.Card.MemberIDs = []string{}
	d.Checklists = []Checklist{}
	d.Comments = []Comment{}
	d.Attachments = []Attachment{}

	board, err := s.GetBoard(d.Card.BoardID)
	if err != nil {
		return CardDetail{}, err
	}
	d.Revision = board.Revision

	lrows, err := s.db.Query(`SELECT l.id, l.name, l.color FROM labels l
		JOIN card_labels cl ON cl.label_id = l.id WHERE cl.card_id = ? ORDER BY l.name COLLATE NOCASE, l.id`, id)
	if err != nil {
		return CardDetail{}, err
	}
	defer lrows.Close()
	for lrows.Next() {
		var l Label
		if err := lrows.Scan(&l.ID, &l.Name, &l.Color); err != nil {
			return CardDetail{}, err
		}
		d.Card.Labels = append(d.Card.Labels, l)
	}
	if err := lrows.Err(); err != nil {
		return CardDetail{}, err
	}

	mrows, err := s.db.Query(`SELECT user_id FROM card_members WHERE card_id = ? ORDER BY user_id`, id)
	if err != nil {
		return CardDetail{}, err
	}
	ids, err := scanIDs(mrows)
	if err != nil {
		return CardDetail{}, err
	}
	d.Card.MemberIDs = ids

	crows, err := s.db.Query(`SELECT id, title, position FROM checklists WHERE card_id = ? ORDER BY position, id`, id)
	if err != nil {
		return CardDetail{}, err
	}
	defer crows.Close()
	index := map[string]int{}
	for crows.Next() {
		var cl Checklist
		if err := crows.Scan(&cl.ID, &cl.Title, &cl.Position); err != nil {
			return CardDetail{}, err
		}
		cl.Items = []CheckItem{}
		index[cl.ID] = len(d.Checklists)
		d.Checklists = append(d.Checklists, cl)
	}
	if err := crows.Err(); err != nil {
		return CardDetail{}, err
	}
	irows, err := s.db.Query(`SELECT i.id, i.checklist_id, i.title, i.done, i.position
		FROM checklist_items i JOIN checklists cl ON cl.id = i.checklist_id
		WHERE cl.card_id = ? ORDER BY i.position, i.id`, id)
	if err != nil {
		return CardDetail{}, err
	}
	defer irows.Close()
	for irows.Next() {
		var item CheckItem
		var clID string
		var done int
		if err := irows.Scan(&item.ID, &clID, &item.Title, &done, &item.Position); err != nil {
			return CardDetail{}, err
		}
		item.Done = done == 1
		if n, ok := index[clID]; ok {
			d.Checklists[n].Items = append(d.Checklists[n].Items, item)
			d.Card.CheckTotal++
			if item.Done {
				d.Card.CheckDone++
			}
		}
	}
	if err := irows.Err(); err != nil {
		return CardDetail{}, err
	}

	cmrows, err := s.db.Query(`SELECT c.id, c.body, c.created_at, COALESCE(c.user_id, ''), COALESCE(u.username, ''), COALESCE(u.display_name, '')
		FROM comments c LEFT JOIN users u ON u.id = c.user_id
		WHERE c.card_id = ? ORDER BY c.created_at, c.id`, id)
	if err != nil {
		return CardDetail{}, err
	}
	defer cmrows.Close()
	for cmrows.Next() {
		var c Comment
		var username, display string
		if err := cmrows.Scan(&c.ID, &c.Body, &c.CreatedAt, &c.UserID, &username, &display); err != nil {
			return CardDetail{}, err
		}
		if c.UserID != "" && username != "" {
			c.User = &UserPublic{ID: c.UserID, Username: username, DisplayName: display}
		}
		d.Comments = append(d.Comments, c)
	}
	if err := cmrows.Err(); err != nil {
		return CardDetail{}, err
	}
	d.Card.CommentCount = len(d.Comments)

	arows, err := s.db.Query(`SELECT id, card_id, filename, mime, size, COALESCE(created_by, ''), created_at FROM attachments WHERE card_id = ? ORDER BY created_at, id`, id)
	if err != nil {
		return CardDetail{}, err
	}
	defer arows.Close()
	for arows.Next() {
		var a Attachment
		if err := arows.Scan(&a.ID, &a.CardID, &a.Filename, &a.Mime, &a.Size, &a.CreatedBy, &a.CreatedAt); err != nil {
			return CardDetail{}, err
		}
		d.Attachments = append(d.Attachments, a)
	}
	d.Card.AttachmentCount = len(d.Attachments)
	return d, arows.Err()
}

// CardBoard returns the board id for a card.
func (s *Store) CardBoard(cardID string) (string, error) {
	var boardID string
	err := s.db.QueryRow(`SELECT board_id FROM cards WHERE id = ?`, cardID).Scan(&boardID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", notFound("Card not found")
	}
	return boardID, err
}

// UpdateCard patches title, description, and due date. Nil fields stay as they are.
// A non-nil empty due date clears it.
func (s *Store) UpdateCard(cardID string, title, description, dueAt *string) (int, error) {
	sets := []string{}
	args := []any{}
	if title != nil {
		t, err := requireText(*title, "Card title", 500)
		if err != nil {
			return 0, err
		}
		sets = append(sets, "title = ?")
		args = append(args, t)
	}
	if description != nil {
		d, err := limitText(*description, "Description", 20000)
		if err != nil {
			return 0, err
		}
		sets = append(sets, "description = ?")
		args = append(args, d)
	}
	if dueAt != nil {
		d, err := parseDue(*dueAt)
		if err != nil {
			return 0, err
		}
		sets = append(sets, "due_at = ?")
		if d == "" {
			args = append(args, nil)
		} else {
			args = append(args, d)
		}
	}
	boardID, err := s.CardBoard(cardID)
	if err != nil {
		return 0, err
	}
	if len(sets) == 0 {
		b, err := s.GetBoard(boardID)
		return b.Revision, err
	}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		q := "UPDATE cards SET " + joinSets(sets) + ", updated_at = ? WHERE id = ?"
		args = append(args, nowUTC(), cardID)
		res, err := tx.Exec(q, args...)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return notFound("Card not found")
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return rev, err
}

func joinSets(sets []string) string {
	out := sets[0]
	for _, s := range sets[1:] {
		out += ", " + s
	}
	return out
}

// MoveCard places a card at index in the destination list.
func (s *Store) MoveCard(cardID, toListID string, index int) (int, error) {
	var rev int
	err := s.withTx(func(tx *sql.Tx) error {
		var boardID, fromList string
		var archived int
		err := tx.QueryRow(`SELECT board_id, list_id, archived FROM cards WHERE id = ?`, cardID).Scan(&boardID, &fromList, &archived)
		if errors.Is(err, sql.ErrNoRows) {
			return notFound("Card not found")
		}
		if err != nil {
			return err
		}
		if archived == 1 {
			return bad("That card is archived")
		}
		var listBoard string
		var listArchived int
		err = tx.QueryRow(`SELECT board_id, archived FROM lists WHERE id = ?`, toListID).Scan(&listBoard, &listArchived)
		if errors.Is(err, sql.ErrNoRows) {
			return notFound("List not found")
		}
		if err != nil {
			return err
		}
		if listBoard != boardID {
			return bad("Cannot move a card to another board")
		}
		if listArchived == 1 {
			return bad("That list is archived")
		}
		rows, err := tx.Query(`SELECT id FROM cards WHERE list_id = ? AND archived = 0 AND id != ? ORDER BY position, id`, toListID, cardID)
		if err != nil {
			return err
		}
		ids, err := scanIDs(rows)
		if err != nil {
			return err
		}
		if index < 0 {
			index = 0
		}
		if index > len(ids) {
			index = len(ids)
		}
		next := make([]string, 0, len(ids)+1)
		next = append(next, ids[:index]...)
		next = append(next, cardID)
		next = append(next, ids[index:]...)
		ids = next
		if _, err := tx.Exec(`UPDATE cards SET list_id = ?, updated_at = ? WHERE id = ?`, toListID, nowUTC(), cardID); err != nil {
			return err
		}
		for i, id := range ids {
			if _, err := tx.Exec(`UPDATE cards SET position = ? WHERE id = ?`, i, id); err != nil {
				return err
			}
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return rev, err
}

// SetCardArchived archives or restores a card.
func (s *Store) SetCardArchived(cardID string, archived bool) (int, error) {
	boardID, err := s.CardBoard(cardID)
	if err != nil {
		return 0, err
	}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		if archived {
			if _, err := tx.Exec(`UPDATE cards SET archived = 1, updated_at = ? WHERE id = ?`, nowUTC(), cardID); err != nil {
				return err
			}
		} else {
			var listID string
			if err := tx.QueryRow(`SELECT list_id FROM cards WHERE id = ?`, cardID).Scan(&listID); err != nil {
				return err
			}
			pos, err := nextPos(tx, `SELECT COALESCE(MAX(position), -1) + 1 FROM cards WHERE list_id = ? AND archived = 0`, listID)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE cards SET archived = 0, position = ?, updated_at = ? WHERE id = ?`, pos, nowUTC(), cardID); err != nil {
				return err
			}
		}
		rev, err = touchBoard(tx, boardID, true)
		return err
	})
	return rev, err
}

// DeleteCard permanently removes an archived card and returns attachment ids.
func (s *Store) DeleteCard(cardID string) ([]string, int, error) {
	var ids []string
	var rev int
	err := s.withTx(func(tx *sql.Tx) error {
		var archived int
		var boardID string
		err := tx.QueryRow(`SELECT archived, board_id FROM cards WHERE id = ?`, cardID).Scan(&archived, &boardID)
		if errors.Is(err, sql.ErrNoRows) {
			return notFound("Card not found")
		}
		if err != nil {
			return err
		}
		if archived == 0 {
			return bad("Archive the card before deleting it")
		}
		ids, err = attachmentIDs(tx, `SELECT id FROM attachments WHERE card_id = ?`, cardID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM cards WHERE id = ?`, cardID); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, true)
		return err
	})
	return ids, rev, err
}

func (s *Store) cardBoardTx(tx *sql.Tx, cardID string) (string, error) {
	var boardID string
	err := tx.QueryRow(`SELECT board_id FROM cards WHERE id = ?`, cardID).Scan(&boardID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", notFound("Card not found")
	}
	return boardID, err
}

// AddCardLabel tags a card. The label must belong to the same board.
func (s *Store) AddCardLabel(cardID, labelID string) (int, error) {
	var rev int
	err := s.withTx(func(tx *sql.Tx) error {
		boardID, err := s.cardBoardTx(tx, cardID)
		if err != nil {
			return err
		}
		var labelBoard string
		err = tx.QueryRow(`SELECT board_id FROM labels WHERE id = ?`, labelID).Scan(&labelBoard)
		if errors.Is(err, sql.ErrNoRows) {
			return notFound("Label not found")
		}
		if err != nil {
			return err
		}
		if labelBoard != boardID {
			return bad("That label is not on this board")
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO card_labels (card_id, label_id) VALUES (?, ?)`, cardID, labelID); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return rev, err
}

// RemoveCardLabel untags a card.
func (s *Store) RemoveCardLabel(cardID, labelID string) (int, error) {
	boardID, err := s.CardBoard(cardID)
	if err != nil {
		return 0, err
	}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM card_labels WHERE card_id = ? AND label_id = ?`, cardID, labelID); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return rev, err
}

// CreateLabel adds a board label.
func (s *Store) CreateLabel(boardID, name, color string) (Label, int, error) {
	name, err := limitText(name, "Label name", 40)
	if err != nil {
		return Label{}, 0, err
	}
	if !labelColors[color] {
		return Label{}, 0, bad("Unknown label color")
	}
	l := Label{ID: newID(), BoardID: boardID, Name: name, Color: color}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM boards WHERE id = ?`, boardID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return notFound("Board not found")
		}
		if _, err := tx.Exec(`INSERT INTO labels (id, board_id, name, color) VALUES (?, ?, ?, ?)`, l.ID, boardID, name, color); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return l, rev, err
}

// UpdateLabel edits a label's name and color.
func (s *Store) UpdateLabel(id, name, color string) (int, error) {
	name, err := limitText(name, "Label name", 40)
	if err != nil {
		return 0, err
	}
	if !labelColors[color] {
		return 0, bad("Unknown label color")
	}
	var boardID string
	err = s.db.QueryRow(`SELECT board_id FROM labels WHERE id = ?`, id).Scan(&boardID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, notFound("Label not found")
	}
	if err != nil {
		return 0, err
	}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE labels SET name = ?, color = ? WHERE id = ?`, name, color, id); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return rev, err
}

// DeleteLabel removes a label from the board and every card.
func (s *Store) DeleteLabel(id string) (int, error) {
	var boardID string
	err := s.db.QueryRow(`SELECT board_id FROM labels WHERE id = ?`, id).Scan(&boardID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, notFound("Label not found")
	}
	if err != nil {
		return 0, err
	}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM labels WHERE id = ?`, id); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return rev, err
}

// AddCardMember assigns a person to a card.
func (s *Store) AddCardMember(cardID, userID string) (int, error) {
	u, err := s.getUser(userID)
	if err != nil {
		return 0, err
	}
	if u.Disabled {
		return 0, bad("That person is disabled")
	}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		boardID, err := s.cardBoardTx(tx, cardID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO card_members (card_id, user_id) VALUES (?, ?)`, cardID, userID); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return rev, err
}

// RemoveCardMember unassigns a person.
func (s *Store) RemoveCardMember(cardID, userID string) (int, error) {
	boardID, err := s.CardBoard(cardID)
	if err != nil {
		return 0, err
	}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM card_members WHERE card_id = ? AND user_id = ?`, cardID, userID); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return rev, err
}

// CreateChecklist adds a punch list.
func (s *Store) CreateChecklist(cardID, title string) (Checklist, int, error) {
	title, err := requireText(title, "Checklist name", 200)
	if err != nil {
		return Checklist{}, 0, err
	}
	cl := Checklist{ID: newID(), Title: title, Items: []CheckItem{}}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		boardID, err := s.cardBoardTx(tx, cardID)
		if err != nil {
			return err
		}
		pos, err := nextPos(tx, `SELECT COALESCE(MAX(position), -1) + 1 FROM checklists WHERE card_id = ?`, cardID)
		if err != nil {
			return err
		}
		cl.Position = pos
		if _, err := tx.Exec(`INSERT INTO checklists (id, card_id, title, position) VALUES (?, ?, ?, ?)`, cl.ID, cardID, title, pos); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return cl, rev, err
}

func (s *Store) ChecklistBoard(id string) (string, error) {
	var boardID string
	err := s.db.QueryRow(`SELECT c.board_id FROM checklists cl JOIN cards c ON c.id = cl.card_id WHERE cl.id = ?`, id).Scan(&boardID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", notFound("Checklist not found")
	}
	return boardID, err
}

// RenameChecklist changes a punch list title.
func (s *Store) RenameChecklist(id, title string) (int, error) {
	title, err := requireText(title, "Checklist name", 200)
	if err != nil {
		return 0, err
	}
	boardID, err := s.ChecklistBoard(id)
	if err != nil {
		return 0, err
	}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE checklists SET title = ? WHERE id = ?`, title, id); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return rev, err
}

// DeleteChecklist removes a punch list.
func (s *Store) DeleteChecklist(id string) (int, error) {
	boardID, err := s.ChecklistBoard(id)
	if err != nil {
		return 0, err
	}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM checklists WHERE id = ?`, id); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return rev, err
}

// AddCheckItem appends an item.
func (s *Store) AddCheckItem(checklistID, title string) (CheckItem, int, error) {
	title, err := requireText(title, "Item", 500)
	if err != nil {
		return CheckItem{}, 0, err
	}
	boardID, err := s.ChecklistBoard(checklistID)
	if err != nil {
		return CheckItem{}, 0, err
	}
	item := CheckItem{ID: newID(), Title: title}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		pos, err := nextPos(tx, `SELECT COALESCE(MAX(position), -1) + 1 FROM checklist_items WHERE checklist_id = ?`, checklistID)
		if err != nil {
			return err
		}
		item.Position = pos
		if _, err := tx.Exec(`INSERT INTO checklist_items (id, checklist_id, title, done, position) VALUES (?, ?, ?, 0, ?)`,
			item.ID, checklistID, title, pos); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return item, rev, err
}

func (s *Store) ItemBoard(id string) (string, error) {
	var boardID string
	err := s.db.QueryRow(`SELECT c.board_id FROM checklist_items i
		JOIN checklists cl ON cl.id = i.checklist_id
		JOIN cards c ON c.id = cl.card_id WHERE i.id = ?`, id).Scan(&boardID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", notFound("Checklist item not found")
	}
	return boardID, err
}

// UpdateCheckItem changes the title and/or done flag.
func (s *Store) UpdateCheckItem(id string, title *string, done *bool) (int, error) {
	boardID, err := s.ItemBoard(id)
	if err != nil {
		return 0, err
	}
	if title == nil && done == nil {
		b, err := s.GetBoard(boardID)
		return b.Revision, err
	}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		if title != nil {
			t, err := requireText(*title, "Item", 500)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE checklist_items SET title = ? WHERE id = ?`, t, id); err != nil {
				return err
			}
		}
		if done != nil {
			if _, err := tx.Exec(`UPDATE checklist_items SET done = ? WHERE id = ?`, bint(*done), id); err != nil {
				return err
			}
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return rev, err
}

// DeleteCheckItem removes one line.
func (s *Store) DeleteCheckItem(id string) (int, error) {
	boardID, err := s.ItemBoard(id)
	if err != nil {
		return 0, err
	}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM checklist_items WHERE id = ?`, id); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return rev, err
}

// AddComment writes a comment.
func (s *Store) AddComment(cardID, userID, body string) (Comment, int, error) {
	body, err := requireText(body, "Comment", 10000)
	if err != nil {
		return Comment{}, 0, err
	}
	u, err := s.getUser(userID)
	if err != nil {
		return Comment{}, 0, err
	}
	c := Comment{
		ID: newID(), Body: body, CreatedAt: nowUTC(), UserID: userID,
		User: &UserPublic{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName},
	}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		boardID, err := s.cardBoardTx(tx, cardID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO comments (id, card_id, user_id, body, created_at) VALUES (?, ?, ?, ?, ?)`,
			c.ID, cardID, userID, body, c.CreatedAt); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return c, rev, err
}

// CommentLocation returns the card, board, and author of a comment.
func (s *Store) CommentLocation(id string) (cardID, boardID, userID string, err error) {
	err = s.db.QueryRow(`SELECT c.card_id, cd.board_id, COALESCE(c.user_id, '')
		FROM comments c JOIN cards cd ON cd.id = c.card_id WHERE c.id = ?`, id).Scan(&cardID, &boardID, &userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", notFound("Comment not found")
	}
	return cardID, boardID, userID, err
}

// DeleteComment removes a comment.
func (s *Store) DeleteComment(id string) (int, error) {
	_, boardID, _, err := s.CommentLocation(id)
	if err != nil {
		return 0, err
	}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM comments WHERE id = ?`, id); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return rev, err
}

// AddAttachment records file metadata. The caller stores the bytes.
func (s *Store) AddAttachment(cardID, id, filename, mime string, size int64, userID string) (Attachment, int, error) {
	if filename == "" {
		filename = "file"
	}
	if mime == "" {
		mime = "application/octet-stream"
	}
	a := Attachment{ID: id, CardID: cardID, Filename: filename, Mime: mime, Size: size, CreatedBy: userID, CreatedAt: nowUTC()}
	var rev int
	err := s.withTx(func(tx *sql.Tx) error {
		boardID, err := s.cardBoardTx(tx, cardID)
		if err != nil {
			return err
		}
		a.BoardID = boardID
		if _, err := tx.Exec(`INSERT INTO attachments (id, card_id, filename, mime, size, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, cardID, filename, mime, size, userID, a.CreatedAt); err != nil {
			return err
		}
		rev, err = touchBoard(tx, boardID, false)
		return err
	})
	return a, rev, err
}

// GetAttachment loads metadata and the board id.
func (s *Store) GetAttachment(id string) (Attachment, error) {
	var a Attachment
	err := s.db.QueryRow(`SELECT a.id, a.card_id, a.filename, a.mime, a.size, COALESCE(a.created_by, ''), a.created_at, c.board_id
		FROM attachments a JOIN cards c ON c.id = a.card_id WHERE a.id = ?`, id).
		Scan(&a.ID, &a.CardID, &a.Filename, &a.Mime, &a.Size, &a.CreatedBy, &a.CreatedAt, &a.BoardID)
	if errors.Is(err, sql.ErrNoRows) {
		return Attachment{}, notFound("Attachment not found")
	}
	return a, err
}

// DeleteAttachment removes metadata and returns it so the file can be unlinked.
func (s *Store) DeleteAttachment(id string) (Attachment, int, error) {
	a, err := s.GetAttachment(id)
	if err != nil {
		return Attachment{}, 0, err
	}
	var rev int
	err = s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM attachments WHERE id = ?`, id); err != nil {
			return err
		}
		rev, err = touchBoard(tx, a.BoardID, false)
		return err
	})
	return a, rev, err
}

// AllAttachmentIDs is the set of files that should exist on disk.
func (s *Store) AllAttachmentIDs() (map[string]struct{}, error) {
	rows, err := s.db.Query(`SELECT id FROM attachments`)
	if err != nil {
		return nil, err
	}
	ids, err := scanIDs(rows)
	if err != nil {
		return nil, err
	}
	out := map[string]struct{}{}
	for _, id := range ids {
		out[id] = struct{}{}
	}
	return out, nil
}

// LabelBoard returns the board that owns a label.
func (s *Store) LabelBoard(id string) (string, error) {
	var boardID string
	err := s.db.QueryRow(`SELECT board_id FROM labels WHERE id = ?`, id).Scan(&boardID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", notFound("Label not found")
	}
	return boardID, err
}

func attachmentIDs(tx *sql.Tx, query string, args ...any) ([]string, error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	return scanIDs(rows)
}
