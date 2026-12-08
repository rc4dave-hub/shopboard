package server

import (
	"net/http"

	"shopboard/internal/store"
)

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	n, err := s.store.UserCount()
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	open, err := s.store.RegistrationOpen()
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hasUsers": n > 0, "registrationOpen": open})
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		Password    string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, err := s.store.Register(body.Username, body.DisplayName, body.Password)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.startSession(w, u)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, err := s.store.Authenticate(body.Username, body.Password)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.startSession(w, u)
}

func (s *Server) startSession(w http.ResponseWriter, u store.User) {
	token, err := s.store.CreateSession(u.ID)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.setSession(w, token)
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_ = s.store.DeleteSession(c.Value)
	}
	s.clearSession(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.store.ChangePassword(u.ID, body.CurrentPassword, body.NewPassword); err != nil {
		writeStoreErr(w, err)
		return
	}
	s.clearSession(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	users, err := s.store.ListUsers(u.IsAdmin)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	var body struct {
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		Password    string `json:"password"`
		IsAdmin     bool   `json:"isAdmin"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, err := s.store.CreateUser(body.Username, body.DisplayName, body.Password, body.IsAdmin)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	var body struct {
		DisplayName *string `json:"displayName"`
		Disabled    *bool   `json:"disabled"`
		IsAdmin     *bool   `json:"isAdmin"`
		Password    *string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, err := s.store.UpdateUser(actor, r.PathValue("userID"), store.UserPatch{
		DisplayName: body.DisplayName,
		Disabled:    body.Disabled,
		IsAdmin:     body.IsAdmin,
		Password:    body.Password,
	})
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteUser(actor, r.PathValue("userID")); err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireUser(w, r); !ok {
		return
	}
	open, err := s.store.RegistrationOpen()
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"registrationOpen": open})
}

func (s *Server) patchSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	var body struct {
		RegistrationOpen bool `json:"registrationOpen"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.store.SetRegistrationOpen(body.RegistrationOpen); err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"registrationOpen": body.RegistrationOpen})
}

func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	exp, err := s.store.ExportAll()
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="shopboard-export.json"`)
	writeJSON(w, http.StatusOK, exp)
}

func (s *Server) listBoards(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	s.writeHome(w, u, false)
}

func (s *Server) syncHome(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	current, err := s.store.HomeRevision()
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	if rev, ok := atoiRev(r.URL.Query().Get("revision")); ok && rev == current {
		writeJSON(w, http.StatusOK, map[string]any{"changed": false, "revision": current})
		return
	}
	s.writeHome(w, u, true)
}

func (s *Server) writeHome(w http.ResponseWriter, u store.User, changed bool) {
	rev, active, archived, err := s.store.ListBoards(u)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	body := map[string]any{"revision": rev, "boards": active, "archived": archived}
	if changed {
		body["changed"] = true
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) createBoard(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireUser(w, r)
	if !ok || !allowAdmin(w, u) {
		return
	}
	var body struct {
		Title    string `json:"title"`
		Template bool   `json:"template"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	b, err := s.store.CreateBoard(u.ID, body.Title, body.Template)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, b.Revision, map[string]any{"board": b})
}

func (s *Server) reorderBoards(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.store.ReorderBoards(u, body.IDs); err != nil {
		writeStoreErr(w, err)
		return
	}
	rev, err := s.store.HomeRevision()
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"boardsRevision": rev})
}

func (s *Server) getBoard(w http.ResponseWriter, r *http.Request) {
	_, _, ok := s.requireBoard(w, r)
	if !ok {
		return
	}
	s.writeBoard(w, r.PathValue("boardID"), false)
}

func (s *Server) syncBoard(w http.ResponseWriter, r *http.Request) {
	_, b, ok := s.requireBoard(w, r)
	if !ok {
		return
	}
	if rev, ok := atoiRev(r.URL.Query().Get("revision")); ok && rev == b.Revision {
		writeJSON(w, http.StatusOK, map[string]any{"changed": false, "revision": b.Revision})
		return
	}
	s.writeBoard(w, b.ID, true)
}

func (s *Server) writeBoard(w http.ResponseWriter, boardID string, changed bool) {
	p, err := s.store.LoadBoard(boardID)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	users, err := s.store.ListUsers(true)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, boardView{Changed: changed, BoardPayload: p, Users: users})
}

type boardView struct {
	Changed bool `json:"changed,omitempty"`
	store.BoardPayload
	Users []store.User `json:"users"`
}

func (s *Server) patchBoard(w http.ResponseWriter, r *http.Request) {
	_, _, ok := s.requireBoard(w, r)
	if !ok {
		return
	}
	var body struct {
		Title      *string `json:"title"`
		Visibility *string `json:"visibility"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	b, err := s.store.UpdateBoard(r.PathValue("boardID"), body.Title, body.Visibility)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, b.Revision, map[string]any{"board": b})
}

func (s *Server) archiveBoard(w http.ResponseWriter, r *http.Request) {
	s.setBoardArchived(w, r, true)
}

func (s *Server) restoreBoard(w http.ResponseWriter, r *http.Request) {
	s.setBoardArchived(w, r, false)
}

func (s *Server) setBoardArchived(w http.ResponseWriter, r *http.Request, archived bool) {
	_, b, ok := s.requireBoard(w, r)
	if !ok {
		return
	}
	if err := s.store.SetBoardArchived(b.ID, archived); err != nil {
		writeStoreErr(w, err)
		return
	}
	updated, err := s.store.GetBoard(b.ID)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, updated.Revision, nil)
}

func (s *Server) deleteBoard(w http.ResponseWriter, r *http.Request) {
	_, b, ok := s.requireBoard(w, r)
	if !ok {
		return
	}
	ids, err := s.store.DeleteBoard(b.ID)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.removeFiles(ids)
	rev, err := s.store.HomeRevision()
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"boardsRevision": rev})
}

func (s *Server) addBoardMember(w http.ResponseWriter, r *http.Request) {
	_, b, ok := s.requireBoard(w, r)
	if !ok {
		return
	}
	var body struct {
		UserID string `json:"userId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.store.AddBoardMember(b.ID, body.UserID); err != nil {
		writeStoreErr(w, err)
		return
	}
	updated, _ := s.store.GetBoard(b.ID)
	s.writeRev(w, updated.Revision, nil)
}

func (s *Server) removeBoardMember(w http.ResponseWriter, r *http.Request) {
	_, b, ok := s.requireBoard(w, r)
	if !ok {
		return
	}
	if err := s.store.RemoveBoardMember(b.ID, r.PathValue("userID")); err != nil {
		writeStoreErr(w, err)
		return
	}
	updated, _ := s.store.GetBoard(b.ID)
	s.writeRev(w, updated.Revision, nil)
}

func (s *Server) createList(w http.ResponseWriter, r *http.Request) {
	u, b, ok := s.requireBoard(w, r)
	if !ok || !allowAdmin(w, u) {
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	l, rev, err := s.store.CreateList(b.ID, body.Title)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, map[string]any{"list": l})
}

func (s *Server) reorderLists(w http.ResponseWriter, r *http.Request) {
	_, b, ok := s.requireBoard(w, r)
	if !ok {
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	rev, err := s.store.ReorderLists(b.ID, body.IDs)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, nil)
}

func (s *Server) createLabel(w http.ResponseWriter, r *http.Request) {
	u, b, ok := s.requireBoard(w, r)
	if !ok || !allowAdmin(w, u) {
		return
	}
	var body struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	l, rev, err := s.store.CreateLabel(b.ID, body.Name, body.Color)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, map[string]any{"label": l})
}

func (s *Server) searchCards(w http.ResponseWriter, r *http.Request) {
	_, b, ok := s.requireBoard(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	query := store.SearchQuery{Q: q.Get("q"), LabelID: q.Get("label"), MemberID: q.Get("member"), Due: q.Get("due")}
	cards, err := s.store.SearchCards(b.ID, query, s.today())
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cards": cards})
}

func (s *Server) renameList(w http.ResponseWriter, r *http.Request) {
	u, l, ok := s.requireList(w, r)
	if !ok {
		return
	}
	_ = u
	var body struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	l, rev, err := s.store.RenameList(l.ID, body.Title)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, map[string]any{"list": l})
}

func (s *Server) archiveList(w http.ResponseWriter, r *http.Request) { s.setListArchived(w, r, true) }
func (s *Server) restoreList(w http.ResponseWriter, r *http.Request) { s.setListArchived(w, r, false) }

func (s *Server) setListArchived(w http.ResponseWriter, r *http.Request, archived bool) {
	u, _, ok := s.requireList(w, r)
	if !ok || !allowAdmin(w, u) {
		return
	}
	rev, err := s.store.SetListArchived(r.PathValue("listID"), archived)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, nil)
}

func (s *Server) deleteList(w http.ResponseWriter, r *http.Request) {
	u, _, ok := s.requireList(w, r)
	if !ok || !allowAdmin(w, u) {
		return
	}
	ids, rev, err := s.store.DeleteList(r.PathValue("listID"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.removeFiles(ids)
	s.writeRev(w, rev, nil)
}

func (s *Server) requireList(w http.ResponseWriter, r *http.Request) (store.User, store.List, bool) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return store.User{}, store.List{}, false
	}
	l, err := s.store.GetList(r.PathValue("listID"))
	if err != nil {
		writeStoreErr(w, err)
		return store.User{}, store.List{}, false
	}
	if !s.allowBoard(w, u, l.BoardID) {
		return store.User{}, store.List{}, false
	}
	return u, l, true
}

func (s *Server) createCard(w http.ResponseWriter, r *http.Request) {
	u, l, ok := s.requireList(w, r)
	if !ok {
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	c, rev, err := s.store.CreateCard(l.ID, body.Title, u.ID)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, map[string]any{"card": c})
}

func (s *Server) requireCard(w http.ResponseWriter, r *http.Request) (store.User, string, bool) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return store.User{}, "", false
	}
	boardID, err := s.store.CardBoard(r.PathValue("cardID"))
	if err != nil {
		writeStoreErr(w, err)
		return store.User{}, "", false
	}
	if !s.allowBoard(w, u, boardID) {
		return store.User{}, "", false
	}
	return u, r.PathValue("cardID"), true
}

func (s *Server) getCard(w http.ResponseWriter, r *http.Request) {
	_, _, ok := s.requireCard(w, r)
	if !ok {
		return
	}
	d, err := s.store.GetCard(r.PathValue("cardID"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) patchCard(w http.ResponseWriter, r *http.Request) {
	_, cardID, ok := s.requireCard(w, r)
	if !ok {
		return
	}
	var body struct {
		Title       *string `json:"title"`
		Description *string `json:"description"`
		DueAt       *string `json:"dueAt"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	rev, err := s.store.UpdateCard(cardID, body.Title, body.Description, body.DueAt)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, nil)
}

func (s *Server) moveCard(w http.ResponseWriter, r *http.Request) {
	_, cardID, ok := s.requireCard(w, r)
	if !ok {
		return
	}
	var body struct {
		ListID string `json:"listId"`
		Index  int    `json:"index"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	rev, err := s.store.MoveCard(cardID, body.ListID, body.Index)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, nil)
}

func (s *Server) archiveCard(w http.ResponseWriter, r *http.Request) { s.setCardArchived(w, r, true) }
func (s *Server) restoreCard(w http.ResponseWriter, r *http.Request) { s.setCardArchived(w, r, false) }

func (s *Server) setCardArchived(w http.ResponseWriter, r *http.Request, archived bool) {
	u, cardID, ok := s.requireCard(w, r)
	if !ok || !allowAdmin(w, u) {
		return
	}
	rev, err := s.store.SetCardArchived(cardID, archived)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, nil)
}

func (s *Server) deleteCard(w http.ResponseWriter, r *http.Request) {
	u, cardID, ok := s.requireCard(w, r)
	if !ok || !allowAdmin(w, u) {
		return
	}
	ids, rev, err := s.store.DeleteCard(cardID)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.removeFiles(ids)
	s.writeRev(w, rev, nil)
}

func (s *Server) addCardLabel(w http.ResponseWriter, r *http.Request) {
	_, cardID, ok := s.requireCard(w, r)
	if !ok {
		return
	}
	var body struct {
		LabelID string `json:"labelId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	rev, err := s.store.AddCardLabel(cardID, body.LabelID)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, nil)
}

func (s *Server) removeCardLabel(w http.ResponseWriter, r *http.Request) {
	_, cardID, ok := s.requireCard(w, r)
	if !ok {
		return
	}
	rev, err := s.store.RemoveCardLabel(cardID, r.PathValue("labelID"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, nil)
}

func (s *Server) addCardMember(w http.ResponseWriter, r *http.Request) {
	_, cardID, ok := s.requireCard(w, r)
	if !ok {
		return
	}
	var body struct {
		UserID string `json:"userId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	rev, err := s.store.AddCardMember(cardID, body.UserID)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, nil)
}

func (s *Server) removeCardMember(w http.ResponseWriter, r *http.Request) {
	_, cardID, ok := s.requireCard(w, r)
	if !ok {
		return
	}
	rev, err := s.store.RemoveCardMember(cardID, r.PathValue("userID"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, nil)
}

func (s *Server) createChecklist(w http.ResponseWriter, r *http.Request) {
	_, cardID, ok := s.requireCard(w, r)
	if !ok {
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	cl, rev, err := s.store.CreateChecklist(cardID, body.Title)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, map[string]any{"checklist": cl})
}

func (s *Server) renameChecklist(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireRelatedBoard(w, r, func() (string, error) {
		return s.store.ChecklistBoard(r.PathValue("checklistID"))
	}); !ok {
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	rev, err := s.store.RenameChecklist(r.PathValue("checklistID"), body.Title)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, nil)
}

func (s *Server) deleteChecklist(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireRelatedBoard(w, r, func() (string, error) {
		return s.store.ChecklistBoard(r.PathValue("checklistID"))
	}); !ok {
		return
	}
	rev, err := s.store.DeleteChecklist(r.PathValue("checklistID"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, nil)
}

func (s *Server) addCheckItem(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireRelatedBoard(w, r, func() (string, error) {
		return s.store.ChecklistBoard(r.PathValue("checklistID"))
	}); !ok {
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	item, rev, err := s.store.AddCheckItem(r.PathValue("checklistID"), body.Title)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, map[string]any{"item": item})
}

func (s *Server) patchCheckItem(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireRelatedBoard(w, r, func() (string, error) {
		return s.store.ItemBoard(r.PathValue("itemID"))
	}); !ok {
		return
	}
	var body struct {
		Title *string `json:"title"`
		Done  *bool   `json:"done"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	rev, err := s.store.UpdateCheckItem(r.PathValue("itemID"), body.Title, body.Done)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, nil)
}

func (s *Server) deleteCheckItem(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireRelatedBoard(w, r, func() (string, error) {
		return s.store.ItemBoard(r.PathValue("itemID"))
	}); !ok {
		return
	}
	rev, err := s.store.DeleteCheckItem(r.PathValue("itemID"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, nil)
}

func (s *Server) addComment(w http.ResponseWriter, r *http.Request) {
	u, cardID, ok := s.requireCard(w, r)
	if !ok {
		return
	}
	var body struct {
		Body string `json:"body"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	c, rev, err := s.store.AddComment(cardID, u.ID, body.Body)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, map[string]any{"comment": c})
}

func (s *Server) deleteComment(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	_, boardID, authorID, err := s.store.CommentLocation(r.PathValue("commentID"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	if !s.allowBoard(w, u, boardID) {
		return
	}
	if authorID != u.ID && !u.IsAdmin {
		writeErr(w, http.StatusForbidden, "You can only delete your own comments")
		return
	}
	rev, err := s.store.DeleteComment(r.PathValue("commentID"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, nil)
}

func (s *Server) patchLabel(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireRelatedBoard(w, r, func() (string, error) {
		return s.store.LabelBoard(r.PathValue("labelID"))
	})
	if !ok || !allowAdmin(w, u) {
		return
	}
	var body struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	rev, err := s.store.UpdateLabel(r.PathValue("labelID"), body.Name, body.Color)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, nil)
}

func (s *Server) deleteLabel(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireRelatedBoard(w, r, func() (string, error) {
		return s.store.LabelBoard(r.PathValue("labelID"))
	})
	if !ok || !allowAdmin(w, u) {
		return
	}
	rev, err := s.store.DeleteLabel(r.PathValue("labelID"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, nil)
}

func (s *Server) requireRelatedBoard(w http.ResponseWriter, r *http.Request, lookup func() (string, error)) (store.User, bool) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return store.User{}, false
	}
	boardID, err := lookup()
	if err != nil {
		writeStoreErr(w, err)
		return store.User{}, false
	}
	if !s.allowBoard(w, u, boardID) {
		return store.User{}, false
	}
	return u, true
}
