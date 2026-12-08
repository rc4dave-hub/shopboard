package server

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"shopboard/internal/store"
)

func testApp(t *testing.T) (*store.Store, http.Handler) {
	t.Helper()
	st, err := store.Open(t.TempDir(), store.Options{BcryptCost: bcrypt.MinCost, Secret: []byte("test-secret-value")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st, New(st, Config{MaxUpload: 64}).Handler()
}

func do(h http.Handler, method, path, cookie string, body any) *httptest.ResponseRecorder {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func decode(t *testing.T, rr *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &m); err != nil {
		t.Fatalf("status %d body %s: %v", rr.Code, rr.Body.String(), err)
	}
	return m
}

func session(t *testing.T, rr *httptest.ResponseRecorder) string {
	t.Helper()
	for _, c := range rr.Result().Cookies() {
		if c.Name == sessionCookie && c.Value != "" {
			return c.Value
		}
	}
	t.Fatalf("no session cookie, status %d body %s", rr.Code, rr.Body.String())
	return ""
}

func TestRegisterLoginAndRoles(t *testing.T) {
	_, h := testApp(t)
	meta := decode(t, do(h, "GET", "/api/meta", "", nil))
	if meta["hasUsers"].(bool) {
		t.Fatal("expected empty shop")
	}
	rr := do(h, "POST", "/api/auth/register", "", map[string]string{
		"username": "david", "displayName": "David", "password": "lathe-pass",
	})
	if rr.Code != 200 {
		t.Fatalf("register: %d %s", rr.Code, rr.Body.String())
	}
	if decode(t, rr)["user"].(map[string]any)["isAdmin"] != true {
		t.Fatal("first account should be admin")
	}
	admin := session(t, rr)

	rr = do(h, "POST", "/api/auth/register", "", map[string]string{
		"username": "ana", "displayName": "Ana", "password": "mill-pass1",
	})
	if rr.Code != 200 {
		t.Fatalf("second register: %d %s", rr.Code, rr.Body.String())
	}
	if decode(t, rr)["user"].(map[string]any)["isAdmin"] == true {
		t.Fatal("second account should not be admin")
	}

	bad := do(h, "POST", "/api/auth/login", "", map[string]string{"username": "david", "password": "nope-nope"})
	if bad.Code != 401 {
		t.Fatalf("bad password: %d", bad.Code)
	}

	rr = do(h, "PATCH", "/api/settings", admin, map[string]any{"registrationOpen": false})
	if rr.Code != 200 {
		t.Fatalf("close registration: %d %s", rr.Code, rr.Body.String())
	}
	closed := do(h, "POST", "/api/auth/register", "", map[string]string{
		"username": "sam", "displayName": "Sam", "password": "bench-pass",
	})
	if closed.Code != 403 {
		t.Fatalf("closed registration: %d %s", closed.Code, closed.Body.String())
	}
	made := do(h, "POST", "/api/users", admin, map[string]any{
		"username": "sam", "displayName": "Sam", "password": "bench-pass",
	})
	if made.Code != 200 {
		t.Fatalf("admin create: %d %s", made.Code, made.Body.String())
	}
	if do(h, "POST", "/api/users", session(t, do(h, "POST", "/api/auth/login", "", map[string]string{
		"username": "ana", "password": "mill-pass1",
	})), map[string]any{"username": "x", "password": "whatever1"}).Code != 403 {
		t.Fatal("non-admin should not create users")
	}
	me := decode(t, do(h, "GET", "/api/auth/me", admin, nil))["user"].(map[string]any)
	if do(h, "DELETE", "/api/users/"+me["id"].(string), admin, nil).Code != 400 {
		t.Fatal("admin should not delete self")
	}
}

func TestBoardFlow(t *testing.T) {
	_, h := testApp(t)
	admin := session(t, do(h, "POST", "/api/auth/register", "", map[string]string{
		"username": "david", "displayName": "David", "password": "lathe-pass",
	}))
	anaRR := do(h, "POST", "/api/auth/register", "", map[string]string{
		"username": "ana", "displayName": "Ana", "password": "mill-pass1",
	})
	anaUser := decode(t, anaRR)["user"].(map[string]any)
	ana := session(t, anaRR)

	board := decode(t, do(h, "POST", "/api/boards", admin, map[string]any{"title": "Floor", "template": true}))["board"].(map[string]any)
	id := board["id"].(string)
	full := decode(t, do(h, "GET", "/api/boards/"+id, admin, nil))
	lists := full["lists"].([]any)
	if len(lists) != 6 || lists[0].(map[string]any)["title"] != "Incoming" {
		t.Fatalf("template lists: %#v", lists)
	}
	labels := full["labels"].([]any)
	if len(labels) < 4 {
		t.Fatal("expected default labels")
	}
	incoming := lists[0].(map[string]any)["id"].(string)
	setup := lists[2].(map[string]any)["id"].(string)

	cardRR := do(h, "POST", "/api/lists/"+incoming+"/cards", admin, map[string]string{"title": "Turn 4140 shaft"})
	if cardRR.Code != 200 {
		t.Fatalf("create card: %d %s", cardRR.Code, cardRR.Body.String())
	}
	cardID := decode(t, cardRR)["card"].(map[string]any)["id"].(string)
	other := decode(t, do(h, "POST", "/api/lists/"+incoming+"/cards", admin, map[string]string{"title": "Face plate"}))["card"].(map[string]any)["id"].(string)

	if do(h, "POST", "/api/cards/"+cardID+"/move", admin, map[string]any{"listId": setup, "index": 0}).Code != 200 {
		t.Fatal("move failed")
	}
	view := decode(t, do(h, "GET", "/api/boards/"+id, admin, nil))
	var moved map[string]any
	for _, raw := range view["cards"].([]any) {
		c := raw.(map[string]any)
		if c["id"] == cardID {
			moved = c
		}
	}
	if moved["listId"] != setup || moved["position"].(float64) != 0 {
		t.Fatalf("card not at start of setup: %#v", moved)
	}

	order := []string{}
	for _, raw := range view["lists"].([]any) {
		l := raw.(map[string]any)
		if l["archived"] != true {
			order = append(order, l["id"].(string))
		}
	}
	order[0], order[1] = order[1], order[0]
	if do(h, "PUT", "/api/boards/"+id+"/lists/reorder", admin, map[string]any{"ids": order}).Code != 200 {
		t.Fatal("reorder lists")
	}
	if do(h, "PUT", "/api/boards/"+id+"/lists/reorder", admin, map[string]any{"ids": order[:2]}).Code != 409 {
		t.Fatal("partial reorder should conflict")
	}

	labelID := labels[0].(map[string]any)["id"].(string)
	if do(h, "POST", "/api/cards/"+cardID+"/labels", admin, map[string]string{"labelId": labelID}).Code != 200 {
		t.Fatal("label")
	}
	if do(h, "POST", "/api/cards/"+cardID+"/members", admin, map[string]string{"userId": anaUser["id"].(string)}).Code != 200 {
		t.Fatal("assign")
	}
	yesterday := time.Now().In(time.Local).AddDate(0, 0, -1).Format("2006-01-02")
	if do(h, "PATCH", "/api/cards/"+cardID, admin, map[string]any{"description": "OD 2.50 inch", "dueAt": yesterday}).Code != 200 {
		t.Fatal("patch card")
	}
	cl := decode(t, do(h, "POST", "/api/cards/"+cardID+"/checklists", admin, map[string]string{"title": "Setup"}))["checklist"].(map[string]any)
	item := decode(t, do(h, "POST", "/api/checklists/"+cl["id"].(string)+"/items", admin, map[string]string{"title": "Indicate the vise"}))["item"].(map[string]any)
	if do(h, "PATCH", "/api/checklist-items/"+item["id"].(string), admin, map[string]any{"done": true}).Code != 200 {
		t.Fatal("check item")
	}
	decode(t, do(h, "POST", "/api/checklists/"+cl["id"].(string)+"/items", admin, map[string]string{"title": "Touch off tools"}))
	if do(h, "POST", "/api/cards/"+cardID+"/comments", ana, map[string]string{"body": "Material is on the rack"}).Code != 200 {
		t.Fatal("comment")
	}

	detail := decode(t, do(h, "GET", "/api/cards/"+cardID, admin, nil))
	if detail["card"].(map[string]any)["checkDone"].(float64) != 1 || detail["card"].(map[string]any)["checkTotal"].(float64) != 2 {
		t.Fatalf("progress: %#v", detail["card"])
	}
	if len(detail["comments"].([]any)) != 1 {
		t.Fatal("expected a comment")
	}

	found := decode(t, do(h, "GET", "/api/boards/"+id+"/search?q=grind&due=overdue", admin, nil))
	if len(found["cards"].([]any)) != 0 {
		t.Fatal("grind should not match")
	}
	found = decode(t, do(h, "GET", "/api/boards/"+id+"/search?q=4140&due=overdue&label="+labelID+"&member="+anaUser["id"].(string), admin, nil))
	if len(found["cards"].([]any)) != 1 {
		t.Fatalf("search: %#v", found)
	}
	_ = other

	if do(h, "POST", "/api/cards/"+cardID+"/archive", admin, map[string]any{}).Code != 200 {
		t.Fatal("archive")
	}
	found = decode(t, do(h, "GET", "/api/boards/"+id+"/search?q=4140", admin, nil))
	if len(found["cards"].([]any)) != 0 {
		t.Fatal("archived card should leave search")
	}
	if do(h, "POST", "/api/cards/"+cardID+"/restore", admin, map[string]any{}).Code != 200 {
		t.Fatal("restore")
	}

	rev := int(decode(t, do(h, "GET", "/api/boards/"+id, ana, nil))["revision"].(float64))
	sync := decode(t, do(h, "GET", "/api/boards/"+id+"/sync?revision="+strconv.Itoa(rev), ana, nil))
	if sync["changed"].(bool) {
		t.Fatal("sync should be quiet when revision matches")
	}
}

func TestPrivateBoardAndExport(t *testing.T) {
	_, h := testApp(t)
	admin := session(t, do(h, "POST", "/api/auth/register", "", map[string]string{
		"username": "david", "displayName": "David", "password": "lathe-pass",
	}))
	anaRR := do(h, "POST", "/api/auth/register", "", map[string]string{
		"username": "ana", "displayName": "Ana", "password": "mill-pass1",
	})
	ana := session(t, anaRR)
	anaID := decode(t, anaRR)["user"].(map[string]any)["id"].(string)
	boardID := decode(t, do(h, "POST", "/api/boards", admin, map[string]any{"title": "Quotes", "template": false}))["board"].(map[string]any)["id"].(string)
	vis := "members"
	if do(h, "PATCH", "/api/boards/"+boardID, admin, map[string]any{"visibility": vis}).Code != 200 {
		t.Fatal("visibility")
	}
	if do(h, "GET", "/api/boards/"+boardID, ana, nil).Code != 404 {
		t.Fatal("ana should not see a private board")
	}
	if do(h, "POST", "/api/boards/"+boardID+"/members", admin, map[string]string{"userId": anaID}).Code != 200 {
		t.Fatal("add member")
	}
	if do(h, "GET", "/api/boards/"+boardID, ana, nil).Code != 200 {
		t.Fatal("member should see the board")
	}
	exp := do(h, "GET", "/api/admin/export", admin, nil)
	if exp.Code != 200 || !strings.Contains(exp.Header().Get("Content-Disposition"), "shopboard-export.json") {
		t.Fatalf("export: %d", exp.Code)
	}
	body := exp.Body.String()
	if strings.Contains(body, "password") || !strings.Contains(body, "shopboard-export-1") || !strings.Contains(body, "Quotes") {
		t.Fatalf("unexpected export: %.200s", body)
	}
	if do(h, "GET", "/api/admin/export", ana, nil).Code != 403 {
		t.Fatal("export is admin only")
	}
}

func TestCrossSiteAndAttachment(t *testing.T) {
	st, h := testApp(t)
	req := httptest.NewRequest("POST", "/api/auth/register", strings.NewReader(`{"username":"david","displayName":"David","password":"lathe-pass"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 403 {
		t.Fatalf("csrf: %d %s", rr.Code, rr.Body.String())
	}

	admin := session(t, do(h, "POST", "/api/auth/register", "", map[string]string{
		"username": "david", "displayName": "David", "password": "lathe-pass",
	}))
	ana := session(t, do(h, "POST", "/api/auth/register", "", map[string]string{
		"username": "ana", "displayName": "Ana", "password": "mill-pass1",
	}))
	boardID := decode(t, do(h, "POST", "/api/boards", admin, map[string]any{"title": "Private", "template": true}))["board"].(map[string]any)["id"].(string)
	if do(h, "PATCH", "/api/boards/"+boardID, admin, map[string]any{"visibility": "members"}).Code != 200 {
		t.Fatal("make private")
	}
	full := decode(t, do(h, "GET", "/api/boards/"+boardID, admin, nil))
	listID := full["lists"].([]any)[0].(map[string]any)["id"].(string)
	cardID := decode(t, do(h, "POST", "/api/lists/"+listID+"/cards", admin, map[string]string{"title": "Print"}))["card"].(map[string]any)["id"].(string)

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "../../secret.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte("drawing-notes"))
	mw.Close()
	up := httptest.NewRequest("POST", "/api/cards/"+cardID+"/attachments", &buf)
	up.Header.Set("Content-Type", mw.FormDataContentType())
	up.AddCookie(&http.Cookie{Name: sessionCookie, Value: admin})
	urr := httptest.NewRecorder()
	h.ServeHTTP(urr, up)
	if urr.Code != 200 {
		t.Fatalf("upload: %d %s", urr.Code, urr.Body.String())
	}
	att := decode(t, urr)["attachment"].(map[string]any)
	if att["filename"] != "secret.txt" {
		t.Fatalf("filename: %#v", att["filename"])
	}
	attID := att["id"].(string)
	got := do(h, "GET", "/api/attachments/"+attID, admin, nil)
	if got.Code != 200 || got.Body.String() != "drawing-notes" {
		t.Fatalf("download: %d %s", got.Code, got.Body.String())
	}
	if do(h, "GET", "/api/attachments/"+attID, "", nil).Code != 401 {
		t.Fatal("download requires auth")
	}
	if do(h, "GET", "/api/attachments/"+attID, ana, nil).Code != 404 {
		t.Fatal("other user should not fetch a private attachment")
	}

	big := httptest.NewRequest("POST", "/api/cards/"+cardID+"/attachments", strings.NewReader(strings.Repeat("x", 80)))
	big.Header.Set("Content-Type", "multipart/form-data; boundary=none")
	big.AddCookie(&http.Cookie{Name: sessionCookie, Value: admin})
	// A real oversized multipart is exercised by MaxBytesReader; the empty/invalid form is enough
	// to prove the handler rejects a bad body. Build a genuine small-over-limit file instead.
	var bigBuf bytes.Buffer
	bmw := multipart.NewWriter(&bigBuf)
	bf, _ := bmw.CreateFormFile("file", "big.txt")
	_, _ = bf.Write(bytes.Repeat([]byte("a"), 80))
	bmw.Close()
	big = httptest.NewRequest("POST", "/api/cards/"+cardID+"/attachments", &bigBuf)
	big.Header.Set("Content-Type", bmw.FormDataContentType())
	big.AddCookie(&http.Cookie{Name: sessionCookie, Value: admin})
	brr := httptest.NewRecorder()
	h.ServeHTTP(brr, big)
	if brr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize: %d %s", brr.Code, brr.Body.String())
	}
	_ = st
}

func TestBoardListForSwitcher(t *testing.T) {
	_, h := testApp(t)
	admin := session(t, do(h, "POST", "/api/auth/register", "", map[string]string{
		"username": "david", "displayName": "David", "password": "lathe-pass",
	}))
	ana := session(t, do(h, "POST", "/api/auth/register", "", map[string]string{
		"username": "ana", "displayName": "Ana", "password": "mill-pass1",
	}))
	floor := decode(t, do(h, "POST", "/api/boards", admin, map[string]any{"title": "Floor", "template": false}))["board"].(map[string]any)["id"].(string)
	quotes := decode(t, do(h, "POST", "/api/boards", admin, map[string]any{"title": "Quotes", "template": false}))["board"].(map[string]any)["id"].(string)
	if do(h, "PATCH", "/api/boards/"+quotes, admin, map[string]any{"visibility": "members"}).Code != 200 {
		t.Fatal("make quotes private")
	}

	anaList := decode(t, do(h, "GET", "/api/boards", ana, nil))
	anaActive := boardTitles(t, anaList["boards"])
	if !containsTitle(anaActive, "Floor") || containsTitle(anaActive, "Quotes") {
		t.Fatalf("ana boards: %v", anaActive)
	}
	if len(boardTitles(t, anaList["archived"])) != 0 {
		t.Fatal("ana should have no archived boards")
	}

	if do(h, "POST", "/api/boards/"+floor+"/archive", admin, map[string]any{}).Code != 200 {
		t.Fatal("archive floor")
	}
	davidList := decode(t, do(h, "GET", "/api/boards", admin, nil))
	if containsTitle(boardTitles(t, davidList["boards"]), "Floor") {
		t.Fatal("archived board should leave the active list")
	}
	if !containsTitle(boardTitles(t, davidList["archived"]), "Floor") {
		t.Fatal("owner should still see the archived board in the archive list")
	}
	if !containsTitle(boardTitles(t, davidList["boards"]), "Quotes") {
		t.Fatal("private board stays on the owner's active list")
	}
	anaAfter := decode(t, do(h, "GET", "/api/boards", ana, nil))
	if containsTitle(boardTitles(t, anaAfter["boards"]), "Floor") || containsTitle(boardTitles(t, anaAfter["boards"]), "Quotes") {
		t.Fatalf("ana active after archive: %v", boardTitles(t, anaAfter["boards"]))
	}
}

func TestDeleteAndRenameLabel(t *testing.T) {
	_, h := testApp(t)
	admin := session(t, do(h, "POST", "/api/auth/register", "", map[string]string{
		"username": "david", "displayName": "David", "password": "lathe-pass",
	}))
	ana := session(t, do(h, "POST", "/api/auth/register", "", map[string]string{
		"username": "ana", "displayName": "Ana", "password": "mill-pass1",
	}))
	boardID := decode(t, do(h, "POST", "/api/boards", admin, map[string]any{"title": "Floor", "template": true}))["board"].(map[string]any)["id"].(string)
	full := decode(t, do(h, "GET", "/api/boards/"+boardID, admin, nil))
	listID := full["lists"].([]any)[0].(map[string]any)["id"].(string)
	labelID := full["labels"].([]any)[0].(map[string]any)["id"].(string)
	cardA := decode(t, do(h, "POST", "/api/lists/"+listID+"/cards", admin, map[string]string{"title": "Shaft"}))["card"].(map[string]any)["id"].(string)
	cardB := decode(t, do(h, "POST", "/api/lists/"+listID+"/cards", admin, map[string]string{"title": "Plate"}))["card"].(map[string]any)["id"].(string)
	if do(h, "POST", "/api/cards/"+cardA+"/labels", admin, map[string]string{"labelId": labelID}).Code != 200 {
		t.Fatal("tag first card")
	}
	if do(h, "POST", "/api/cards/"+cardB+"/labels", admin, map[string]string{"labelId": labelID}).Code != 200 {
		t.Fatal("tag second card")
	}

	if do(h, "PATCH", "/api/boards/"+boardID, admin, map[string]any{"visibility": "members"}).Code != 200 {
		t.Fatal("make private")
	}
	if do(h, "DELETE", "/api/labels/"+labelID, ana, nil).Code != 404 {
		t.Fatal("someone off the board should not delete a label")
	}
	if do(h, "PATCH", "/api/labels/"+labelID, ana, map[string]any{"name": "Nope", "color": "blue"}).Code != 404 {
		t.Fatal("someone off the board should not rename a label")
	}

	if do(h, "PATCH", "/api/labels/"+labelID, admin, map[string]any{"name": "Hot", "color": "red"}).Code != 200 {
		t.Fatal("rename label")
	}
	renamed := decode(t, do(h, "GET", "/api/boards/"+boardID, admin, nil))
	var found bool
	for _, raw := range renamed["labels"].([]any) {
		label := raw.(map[string]any)
		if label["id"] == labelID {
			found = true
			if label["name"] != "Hot" || label["color"] != "red" {
				t.Fatalf("label after rename: %#v", label)
			}
		}
	}
	if !found {
		t.Fatal("renamed label missing")
	}

	if do(h, "DELETE", "/api/labels/"+labelID, admin, nil).Code != 200 {
		t.Fatal("delete label")
	}
	after := decode(t, do(h, "GET", "/api/boards/"+boardID, admin, nil))
	for _, raw := range after["labels"].([]any) {
		if raw.(map[string]any)["id"] == labelID {
			t.Fatal("deleted label still on the board")
		}
	}
	for _, raw := range after["cards"].([]any) {
		card := raw.(map[string]any)
		for _, lab := range card["labels"].([]any) {
			if lab.(map[string]any)["id"] == labelID {
				t.Fatalf("label still on card %v", card["title"])
			}
		}
	}
}

func TestArchiveRestoreAndDeleteCard(t *testing.T) {
	_, h := testApp(t)
	admin := session(t, do(h, "POST", "/api/auth/register", "", map[string]string{
		"username": "david", "displayName": "David", "password": "lathe-pass",
	}))
	boardID := decode(t, do(h, "POST", "/api/boards", admin, map[string]any{"title": "Floor", "template": true}))["board"].(map[string]any)["id"].(string)
	full := decode(t, do(h, "GET", "/api/boards/"+boardID, admin, nil))
	listID := full["lists"].([]any)[0].(map[string]any)["id"].(string)
	cardID := decode(t, do(h, "POST", "/api/lists/"+listID+"/cards", admin, map[string]string{"title": "Shaft"}))["card"].(map[string]any)["id"].(string)

	if do(h, "DELETE", "/api/cards/"+cardID, admin, nil).Code != 400 {
		t.Fatal("permanent delete should wait until the card is archived")
	}
	if do(h, "POST", "/api/cards/"+cardID+"/archive", admin, map[string]any{}).Code != 200 {
		t.Fatal("archive")
	}
	archived := decode(t, do(h, "GET", "/api/cards/"+cardID, admin, nil))
	if archived["card"].(map[string]any)["archived"] != true {
		t.Fatal("card should be archived")
	}
	visible := decode(t, do(h, "GET", "/api/boards/"+boardID, admin, nil))
	for _, raw := range visible["cards"].([]any) {
		card := raw.(map[string]any)
		if card["id"] == cardID && card["archived"] != true {
			t.Fatal("board payload should mark the card archived")
		}
	}
	if do(h, "POST", "/api/cards/"+cardID+"/restore", admin, map[string]any{}).Code != 200 {
		t.Fatal("restore")
	}
	restored := decode(t, do(h, "GET", "/api/cards/"+cardID, admin, nil))
	if restored["card"].(map[string]any)["archived"] == true {
		t.Fatal("restored card is still archived")
	}
	if do(h, "POST", "/api/cards/"+cardID+"/archive", admin, map[string]any{}).Code != 200 {
		t.Fatal("archive again")
	}
	if do(h, "DELETE", "/api/cards/"+cardID, admin, nil).Code != 200 {
		t.Fatal("permanent delete")
	}
	if do(h, "GET", "/api/cards/"+cardID, admin, nil).Code != 404 {
		t.Fatal("deleted card should be gone")
	}
}

func TestShopPermissions(t *testing.T) {
	_, h := testApp(t)
	adminRR := do(h, "POST", "/api/auth/register", "", map[string]string{
		"username": "david", "displayName": "David", "password": "lathe-pass",
	})
	admin := session(t, adminRR)
	anaRR := do(h, "POST", "/api/auth/register", "", map[string]string{
		"username": "ana", "displayName": "Ana", "password": "mill-pass1",
	})
	ana := session(t, anaRR)
	anaID := decode(t, anaRR)["user"].(map[string]any)["id"].(string)

	if do(h, "POST", "/api/boards", "", map[string]any{"title": "Nope", "template": false}).Code != 401 {
		t.Fatal("signed-out visitors cannot create a board")
	}
	if do(h, "POST", "/api/boards", ana, map[string]any{"title": "Nope", "template": false}).Code != 403 {
		t.Fatal("a non-admin cannot create a board")
	}

	boardID := decode(t, do(h, "POST", "/api/boards", admin, map[string]any{"title": "Floor", "template": true}))["board"].(map[string]any)["id"].(string)
	full := decode(t, do(h, "GET", "/api/boards/"+boardID, ana, nil))
	lists := full["lists"].([]any)
	listID := lists[0].(map[string]any)["id"].(string)
	otherList := lists[1].(map[string]any)["id"].(string)
	labelID := full["labels"].([]any)[0].(map[string]any)["id"].(string)

	if do(h, "POST", "/api/boards/"+boardID+"/lists", ana, map[string]string{"title": "Hold rack"}).Code != 403 {
		t.Fatal("a non-admin cannot create a list")
	}
	if do(h, "POST", "/api/boards/"+boardID+"/labels", ana, map[string]string{"name": "Hot", "color": "red"}).Code != 403 {
		t.Fatal("a non-admin cannot create a label")
	}
	if do(h, "DELETE", "/api/labels/"+labelID, ana, nil).Code != 403 {
		t.Fatal("a non-admin cannot delete a label")
	}
	if do(h, "PATCH", "/api/labels/"+labelID, ana, map[string]any{"name": "Hot", "color": "red"}).Code != 403 {
		t.Fatal("a non-admin cannot rename or recolor a label")
	}
	if do(h, "PATCH", "/api/labels/"+labelID, admin, map[string]any{"name": "Hot", "color": "red"}).Code != 200 {
		t.Fatal("an admin can rename and recolor a label")
	}

	cardID := decode(t, do(h, "POST", "/api/lists/"+listID+"/cards", ana, map[string]string{"title": "Face the plate"}))["card"].(map[string]any)["id"].(string)
	if do(h, "PATCH", "/api/cards/"+cardID, ana, map[string]any{"title": "Face the fixture plate"}).Code != 200 {
		t.Fatal("a non-admin can edit a card")
	}
	if do(h, "POST", "/api/cards/"+cardID+"/move", ana, map[string]any{"listId": otherList, "index": 0}).Code != 200 {
		t.Fatal("a non-admin can move a card")
	}
	if do(h, "POST", "/api/cards/"+cardID+"/labels", ana, map[string]string{"labelId": labelID}).Code != 200 {
		t.Fatal("a non-admin can select a label")
	}
	if do(h, "DELETE", "/api/cards/"+cardID+"/labels/"+labelID, ana, nil).Code != 200 {
		t.Fatal("a non-admin can clear a label from a card")
	}
	if do(h, "POST", "/api/cards/"+cardID+"/labels", ana, map[string]string{"labelId": labelID}).Code != 200 {
		t.Fatal("a non-admin can select that label again")
	}
	if do(h, "POST", "/api/cards/"+cardID+"/archive", "", map[string]any{}).Code != 401 {
		t.Fatal("signed-out visitors cannot archive a card")
	}
	if do(h, "POST", "/api/cards/"+cardID+"/archive", ana, map[string]any{}).Code != 403 {
		t.Fatal("a non-admin cannot archive a card")
	}
	if do(h, "POST", "/api/cards/"+cardID+"/archive", admin, map[string]any{}).Code != 200 {
		t.Fatal("an admin can archive a card")
	}
	if do(h, "POST", "/api/cards/"+cardID+"/restore", ana, map[string]any{}).Code != 403 {
		t.Fatal("a non-admin cannot restore an archived card")
	}
	if do(h, "DELETE", "/api/cards/"+cardID, ana, nil).Code != 403 {
		t.Fatal("a non-admin cannot permanently delete an archived card")
	}
	if do(h, "POST", "/api/cards/"+cardID+"/restore", admin, map[string]any{}).Code != 200 {
		t.Fatal("an admin can restore a card")
	}

	hold := decode(t, do(h, "POST", "/api/boards/"+boardID+"/lists", admin, map[string]string{"title": "Hold rack"}))["list"].(map[string]any)["id"].(string)
	if do(h, "PATCH", "/api/lists/"+hold, ana, map[string]string{"title": "Hold"}).Code != 200 {
		t.Fatal("a non-admin can still rename a list")
	}
	if do(h, "POST", "/api/lists/"+hold+"/archive", ana, map[string]any{}).Code != 403 {
		t.Fatal("a non-admin cannot archive a list")
	}
	if do(h, "POST", "/api/lists/"+hold+"/archive", admin, map[string]any{}).Code != 200 {
		t.Fatal("an admin can archive a list")
	}
	if do(h, "POST", "/api/lists/"+hold+"/restore", ana, map[string]any{}).Code != 403 {
		t.Fatal("a non-admin cannot restore an archived list")
	}
	if do(h, "DELETE", "/api/lists/"+hold, ana, nil).Code != 403 {
		t.Fatal("a non-admin cannot permanently delete an archived list")
	}
	if do(h, "POST", "/api/lists/"+hold+"/restore", admin, map[string]any{}).Code != 200 {
		t.Fatal("an admin can restore a list")
	}
	if do(h, "PATCH", "/api/boards/"+boardID, ana, map[string]any{"title": "Floor west"}).Code != 200 {
		t.Fatal("a non-admin can still rename a board")
	}
	if do(h, "POST", "/api/boards/"+boardID+"/archive", ana, map[string]any{}).Code != 200 {
		t.Fatal("a non-admin can still archive a board")
	}
	if do(h, "POST", "/api/boards/"+boardID+"/restore", ana, map[string]any{}).Code != 200 {
		t.Fatal("a non-admin can still restore a board")
	}

	if do(h, "PATCH", "/api/users/"+anaID, admin, map[string]any{"isAdmin": true}).Code != 200 {
		t.Fatal("promote")
	}
	if do(h, "POST", "/api/boards", ana, map[string]any{"title": "CMM", "template": false}).Code != 200 {
		t.Fatal("any administrator can create a board, not only the first account")
	}
	if do(h, "PATCH", "/api/users/"+anaID, admin, map[string]any{"isAdmin": false}).Code != 200 {
		t.Fatal("demote")
	}
	if do(h, "POST", "/api/boards", ana, map[string]any{"title": "Saw", "template": false}).Code != 403 {
		t.Fatal("removing the admin role takes creating boards away")
	}
}

func boardTitles(t *testing.T, raw any) []string {
	t.Helper()
	items, ok := raw.([]any)
	if !ok {
		t.Fatalf("board list was %T", raw)
	}
	var titles []string
	for _, item := range items {
		titles = append(titles, item.(map[string]any)["title"].(string))
	}
	return titles
}

func containsTitle(titles []string, want string) bool {
	for _, title := range titles {
		if title == want {
			return true
		}
	}
	return false
}
