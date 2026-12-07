package store

import "time"

// Export is a JSON snapshot of structured data. It does not include password
// hashes, sessions, or attachment bytes.
type Export struct {
	Format     string         `json:"format"`
	ExportedAt string         `json:"exportedAt"`
	Settings   ExportSettings `json:"settings"`
	Users      []User         `json:"users"`
	Boards     []ExportBoard  `json:"boards"`
}

// ExportSettings is the small set of shop-wide switches.
type ExportSettings struct {
	RegistrationOpen bool `json:"registrationOpen"`
}

// ExportBoard is one board and everything on it.
type ExportBoard struct {
	ID         string         `json:"id"`
	Title      string         `json:"title"`
	Visibility string         `json:"visibility"`
	Archived   bool           `json:"archived"`
	Position   int            `json:"position"`
	CreatedBy  string         `json:"createdBy,omitempty"`
	CreatedAt  string         `json:"createdAt"`
	UpdatedAt  string         `json:"updatedAt"`
	Members    []ExportMember `json:"members"`
	Labels     []Label        `json:"labels"`
	Lists      []ExportList   `json:"lists"`
}

// ExportMember is a board membership.
type ExportMember struct {
	UserID string `json:"userId"`
	Role   string `json:"role"`
}

// ExportList is a column, including archived cards.
type ExportList struct {
	ID       string       `json:"id"`
	Title    string       `json:"title"`
	Position int          `json:"position"`
	Archived bool         `json:"archived"`
	Cards    []ExportCard `json:"cards"`
}

// ExportCard is a card with its checklists, comments, and attachment metadata.
type ExportCard struct {
	ID          string             `json:"id"`
	Title       string             `json:"title"`
	Description string             `json:"description"`
	DueAt       string             `json:"dueAt,omitempty"`
	Position    int                `json:"position"`
	Archived    bool               `json:"archived"`
	CreatedBy   string             `json:"createdBy,omitempty"`
	CreatedAt   string             `json:"createdAt"`
	UpdatedAt   string             `json:"updatedAt"`
	LabelIDs    []string           `json:"labelIds"`
	MemberIDs   []string           `json:"memberIds"`
	Checklists  []Checklist        `json:"checklists"`
	Comments    []ExportComment    `json:"comments"`
	Attachments []ExportAttachment `json:"attachments"`
}

// ExportComment keeps the author id even if the account is later removed.
type ExportComment struct {
	ID        string `json:"id"`
	UserID    string `json:"userId,omitempty"`
	Body      string `json:"body"`
	CreatedAt string `json:"createdAt"`
}

// ExportAttachment names the file stored as /data/attachments/<id>.
type ExportAttachment struct {
	ID        string `json:"id"`
	Filename  string `json:"filename"`
	Mime      string `json:"mime"`
	Size      int64  `json:"size"`
	CreatedBy string `json:"createdBy,omitempty"`
	CreatedAt string `json:"createdAt"`
}

// ExportAll dumps every board. Callers must already have checked that the
// person is an administrator.
func (s *Store) ExportAll() (Export, error) {
	open, err := s.RegistrationOpen()
	if err != nil {
		return Export{}, err
	}
	users, err := s.ListUsers(true)
	if err != nil {
		return Export{}, err
	}
	rows, err := s.db.Query(`SELECT id FROM boards ORDER BY position, title COLLATE NOCASE`)
	if err != nil {
		return Export{}, err
	}
	ids, err := scanIDs(rows)
	if err != nil {
		return Export{}, err
	}
	out := Export{
		Format:     "shopboard-export-1",
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		Settings:   ExportSettings{RegistrationOpen: open},
		Users:      users,
		Boards:     []ExportBoard{},
	}
	for _, id := range ids {
		b, err := s.exportBoard(id)
		if err != nil {
			return Export{}, err
		}
		out.Boards = append(out.Boards, b)
	}
	return out, nil
}

func (s *Store) exportBoard(id string) (ExportBoard, error) {
	b, err := s.GetBoard(id)
	if err != nil {
		return ExportBoard{}, err
	}
	eb := ExportBoard{
		ID: b.ID, Title: b.Title, Visibility: b.Visibility, Archived: b.Archived,
		Position: b.Position, CreatedBy: b.CreatedBy, CreatedAt: b.CreatedAt, UpdatedAt: b.UpdatedAt,
		Members: []ExportMember{}, Labels: []Label{}, Lists: []ExportList{},
	}
	mrows, err := s.db.Query(`SELECT user_id, role FROM board_members WHERE board_id = ? ORDER BY role, user_id`, id)
	if err != nil {
		return ExportBoard{}, err
	}
	defer mrows.Close()
	for mrows.Next() {
		var m ExportMember
		if err := mrows.Scan(&m.UserID, &m.Role); err != nil {
			return ExportBoard{}, err
		}
		eb.Members = append(eb.Members, m)
	}
	if err := mrows.Err(); err != nil {
		return ExportBoard{}, err
	}
	lrows, err := s.db.Query(`SELECT id, name, color FROM labels WHERE board_id = ? ORDER BY name COLLATE NOCASE, id`, id)
	if err != nil {
		return ExportBoard{}, err
	}
	defer lrows.Close()
	for lrows.Next() {
		var l Label
		if err := lrows.Scan(&l.ID, &l.Name, &l.Color); err != nil {
			return ExportBoard{}, err
		}
		l.BoardID = id
		eb.Labels = append(eb.Labels, l)
	}
	if err := lrows.Err(); err != nil {
		return ExportBoard{}, err
	}
	listRows, err := s.db.Query(`SELECT id, title, position, archived FROM lists WHERE board_id = ? ORDER BY position, id`, id)
	if err != nil {
		return ExportBoard{}, err
	}
	for listRows.Next() {
		var l ExportList
		var arch int
		if err := listRows.Scan(&l.ID, &l.Title, &l.Position, &arch); err != nil {
			listRows.Close()
			return ExportBoard{}, err
		}
		l.Archived = arch == 1
		l.Cards = []ExportCard{}
		eb.Lists = append(eb.Lists, l)
	}
	err = listRows.Err()
	listRows.Close()
	if err != nil {
		return ExportBoard{}, err
	}
	for i := range eb.Lists {
		cards, err := s.exportCards(eb.Lists[i].ID)
		if err != nil {
			return ExportBoard{}, err
		}
		eb.Lists[i].Cards = cards
	}
	return eb, nil
}

func (s *Store) exportCards(listID string) ([]ExportCard, error) {
	rows, err := s.db.Query(`SELECT id, title, description, COALESCE(due_at, ''), position, archived, COALESCE(created_by, ''), created_at, updated_at
		FROM cards WHERE list_id = ? ORDER BY position, id`, listID)
	if err != nil {
		return nil, err
	}
	out := []ExportCard{}
	var ids []string
	for rows.Next() {
		var c ExportCard
		var arch int
		if err := rows.Scan(&c.ID, &c.Title, &c.Description, &c.DueAt, &c.Position, &arch, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.Archived = arch == 1
		c.LabelIDs = []string{}
		c.MemberIDs = []string{}
		c.Checklists = []Checklist{}
		c.Comments = []ExportComment{}
		c.Attachments = []ExportAttachment{}
		out = append(out, c)
		ids = append(ids, c.ID)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	byID := map[string]*ExportCard{}
	for i := range out {
		byID[out[i].ID] = &out[i]
	}
	for _, id := range ids {
		detail, err := s.GetCard(id)
		if err != nil {
			return nil, err
		}
		card := byID[id]
		for _, l := range detail.Card.Labels {
			card.LabelIDs = append(card.LabelIDs, l.ID)
		}
		card.MemberIDs = append(card.MemberIDs, detail.Card.MemberIDs...)
		card.Checklists = detail.Checklists
		for _, c := range detail.Comments {
			card.Comments = append(card.Comments, ExportComment{ID: c.ID, UserID: c.UserID, Body: c.Body, CreatedAt: c.CreatedAt})
		}
		for _, a := range detail.Attachments {
			card.Attachments = append(card.Attachments, ExportAttachment{
				ID: a.ID, Filename: a.Filename, Mime: a.Mime, Size: a.Size, CreatedBy: a.CreatedBy, CreatedAt: a.CreatedAt,
			})
		}
	}
	return out, nil
}
