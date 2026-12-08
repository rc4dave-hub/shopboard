package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"path"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"shopboard/internal/store"
	"shopboard/internal/web"
)

const sessionCookie = "shopboard_session"

// Config tunes the HTTP server.
type Config struct {
	MaxUpload    int64
	SecureCookie bool
	Location     *time.Location
}

// Server serves the API and the built frontend.
type Server struct {
	store     *store.Store
	maxUpload int64
	secure    bool
	loc       *time.Location
}

// New builds a server around an open store.
func New(st *store.Store, cfg Config) *Server {
	if cfg.MaxUpload <= 0 {
		cfg.MaxUpload = 25 << 20
	}
	if cfg.Location == nil {
		cfg.Location = time.Local
	}
	return &Server{store: st, maxUpload: cfg.MaxUpload, secure: cfg.SecureCookie, loc: cfg.Location}
}

// Handler is the root HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/meta", s.meta)

	mux.HandleFunc("POST /api/auth/register", s.register)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("GET /api/auth/me", s.me)
	mux.HandleFunc("POST /api/auth/password", s.changePassword)

	mux.HandleFunc("GET /api/users", s.listUsers)
	mux.HandleFunc("POST /api/users", s.createUser)
	mux.HandleFunc("PATCH /api/users/{userID}", s.updateUser)
	mux.HandleFunc("DELETE /api/users/{userID}", s.deleteUser)

	mux.HandleFunc("GET /api/settings", s.getSettings)
	mux.HandleFunc("PATCH /api/settings", s.patchSettings)
	mux.HandleFunc("GET /api/admin/export", s.export)

	mux.HandleFunc("GET /api/sync", s.syncHome)
	mux.HandleFunc("GET /api/boards", s.listBoards)
	mux.HandleFunc("POST /api/boards", s.createBoard)
	mux.HandleFunc("PUT /api/boards/reorder", s.reorderBoards)
	mux.HandleFunc("GET /api/boards/{boardID}", s.getBoard)
	mux.HandleFunc("GET /api/boards/{boardID}/sync", s.syncBoard)
	mux.HandleFunc("PATCH /api/boards/{boardID}", s.patchBoard)
	mux.HandleFunc("POST /api/boards/{boardID}/archive", s.archiveBoard)
	mux.HandleFunc("POST /api/boards/{boardID}/restore", s.restoreBoard)
	mux.HandleFunc("DELETE /api/boards/{boardID}", s.deleteBoard)
	mux.HandleFunc("POST /api/boards/{boardID}/members", s.addBoardMember)
	mux.HandleFunc("DELETE /api/boards/{boardID}/members/{userID}", s.removeBoardMember)
	mux.HandleFunc("POST /api/boards/{boardID}/lists", s.createList)
	mux.HandleFunc("PUT /api/boards/{boardID}/lists/reorder", s.reorderLists)
	mux.HandleFunc("POST /api/boards/{boardID}/labels", s.createLabel)
	mux.HandleFunc("GET /api/boards/{boardID}/search", s.searchCards)

	mux.HandleFunc("PATCH /api/lists/{listID}", s.renameList)
	mux.HandleFunc("POST /api/lists/{listID}/archive", s.archiveList)
	mux.HandleFunc("POST /api/lists/{listID}/restore", s.restoreList)
	mux.HandleFunc("DELETE /api/lists/{listID}", s.deleteList)
	mux.HandleFunc("POST /api/lists/{listID}/cards", s.createCard)

	mux.HandleFunc("GET /api/cards/{cardID}", s.getCard)
	mux.HandleFunc("PATCH /api/cards/{cardID}", s.patchCard)
	mux.HandleFunc("POST /api/cards/{cardID}/move", s.moveCard)
	mux.HandleFunc("POST /api/cards/{cardID}/archive", s.archiveCard)
	mux.HandleFunc("POST /api/cards/{cardID}/restore", s.restoreCard)
	mux.HandleFunc("DELETE /api/cards/{cardID}", s.deleteCard)
	mux.HandleFunc("POST /api/cards/{cardID}/labels", s.addCardLabel)
	mux.HandleFunc("DELETE /api/cards/{cardID}/labels/{labelID}", s.removeCardLabel)
	mux.HandleFunc("POST /api/cards/{cardID}/members", s.addCardMember)
	mux.HandleFunc("DELETE /api/cards/{cardID}/members/{userID}", s.removeCardMember)
	mux.HandleFunc("POST /api/cards/{cardID}/checklists", s.createChecklist)
	mux.HandleFunc("POST /api/cards/{cardID}/comments", s.addComment)
	mux.HandleFunc("POST /api/cards/{cardID}/attachments", s.uploadAttachment)

	mux.HandleFunc("PATCH /api/labels/{labelID}", s.patchLabel)
	mux.HandleFunc("DELETE /api/labels/{labelID}", s.deleteLabel)
	mux.HandleFunc("PATCH /api/checklists/{checklistID}", s.renameChecklist)
	mux.HandleFunc("DELETE /api/checklists/{checklistID}", s.deleteChecklist)
	mux.HandleFunc("POST /api/checklists/{checklistID}/items", s.addCheckItem)
	mux.HandleFunc("PATCH /api/checklist-items/{itemID}", s.patchCheckItem)
	mux.HandleFunc("DELETE /api/checklist-items/{itemID}", s.deleteCheckItem)
	mux.HandleFunc("DELETE /api/comments/{commentID}", s.deleteComment)
	mux.HandleFunc("GET /api/attachments/{attachmentID}", s.downloadAttachment)
	mux.HandleFunc("DELETE /api/attachments/{attachmentID}", s.deleteAttachment)

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "Not found")
	})
	mux.Handle("/", s.static())
	return s.middleware(mux)
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic", "err", rec, "stack", string(debug.Stack()))
				writeErr(w, http.StatusInternalServerError, "Something went wrong")
			}
		}()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Robots-Tag", "noindex")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")

		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			site := r.Header.Get("Sec-Fetch-Site")
			if site != "" && site != "same-origin" && site != "none" {
				writeErr(w, http.StatusForbidden, "Cross-site request blocked")
				return
			}
		}

		start := time.Now()
		rw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rw, r)
		if shouldLog(r.URL.Path, r.Method, rw.status) {
			slog.Info("request", "method", r.Method, "path", r.URL.Path, "status", rw.status, "ms", time.Since(start).Milliseconds())
		}
	})
}

func shouldLog(path, method string, status int) bool {
	if status >= 400 {
		return true
	}
	if strings.HasPrefix(path, "/assets/") {
		return false
	}
	if method == http.MethodGet && (path == "/api/health" || path == "/api/sync" || strings.HasSuffix(path, "/sync")) {
		return false
	}
	return strings.HasPrefix(path, "/api/")
}

func (s *Server) static() http.Handler {
	fsys := web.FS()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeErr(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" || name == "." {
			name = "index.html"
		}
		serve := func(fileName string) bool {
			f, err := fsys.Open(fileName)
			if err != nil {
				return false
			}
			defer f.Close()
			stat, err := f.Stat()
			if err != nil || stat.IsDir() {
				return false
			}
			seeker, ok := f.(interface {
				Read([]byte) (int, error)
				Seek(int64, int) (int64, error)
			})
			if !ok {
				return false
			}
			if fileName == "index.html" {
				w.Header().Set("Cache-Control", "no-cache")
			} else if strings.HasPrefix(fileName, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.ServeContent(w, r, stat.Name(), stat.ModTime(), seeker)
			return true
		}
		if serve(name) {
			return
		}
		if strings.HasPrefix(name, "assets/") {
			http.NotFound(w, r)
			return
		}
		if !serve("index.html") {
			http.NotFound(w, r)
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(code int) {
	if w.wrote {
		return
	}
	w.wrote = true
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeStoreErr(w http.ResponseWriter, err error) {
	var se *store.Error
	if errors.As(err, &se) {
		writeErr(w, se.Status, se.Msg)
		return
	}
	slog.Error("request failed", "err", err)
	writeErr(w, http.StatusInternalServerError, "Something went wrong")
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeErr(w, http.StatusBadRequest, "Request body was not valid JSON")
		return false
	}
	return true
}

func (s *Server) userFrom(r *http.Request) (store.User, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return store.User{}, &store.Error{Status: http.StatusUnauthorized, Msg: "Sign in required"}
	}
	return s.store.UserByToken(c.Value)
}

func (s *Server) requireUser(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	u, err := s.userFrom(r)
	if err != nil {
		writeStoreErr(w, err)
		return store.User{}, false
	}
	return u, true
}

func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return store.User{}, false
	}
	if !allowAdmin(w, u) {
		return store.User{}, false
	}
	return u, true
}

func allowAdmin(w http.ResponseWriter, u store.User) bool {
	if u.IsAdmin {
		return true
	}
	writeErr(w, http.StatusForbidden, "Administrator only")
	return false
}

func (s *Server) allowBoard(w http.ResponseWriter, u store.User, boardID string) bool {
	b, err := s.store.GetBoard(boardID)
	if err != nil {
		writeStoreErr(w, err)
		return false
	}
	ok, err := s.store.CanAccess(u, b)
	if err != nil {
		writeStoreErr(w, err)
		return false
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "Not found")
		return false
	}
	return true
}

func (s *Server) requireBoard(w http.ResponseWriter, r *http.Request) (store.User, store.Board, bool) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return store.User{}, store.Board{}, false
	}
	b, err := s.store.GetBoard(r.PathValue("boardID"))
	if err != nil {
		writeStoreErr(w, err)
		return store.User{}, store.Board{}, false
	}
	access, err := s.store.CanAccess(u, b)
	if err != nil {
		writeStoreErr(w, err)
		return store.User{}, store.Board{}, false
	}
	if !access {
		writeErr(w, http.StatusNotFound, "Board not found")
		return store.User{}, store.Board{}, false
	}
	return u, b, true
}

func (s *Server) setSession(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.secure,
		MaxAge:   30 * 24 * 3600,
	})
}

func (s *Server) clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.secure,
		MaxAge:   -1,
	})
}

func (s *Server) writeRev(w http.ResponseWriter, rev int, extra map[string]any) {
	home, err := s.store.HomeRevision()
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	body := map[string]any{"revision": rev, "boardsRevision": home}
	for k, v := range extra {
		body[k] = v
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) today() time.Time { return time.Now().In(s.loc) }

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

func atoiRev(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}
