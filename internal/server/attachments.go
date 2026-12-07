package server

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"shopboard/internal/store"
)

func (s *Server) uploadAttachment(w http.ResponseWriter, r *http.Request) {
	u, cardID, ok := s.requireCard(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.maxUpload+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "Could not read the upload. It may be larger than the limit.")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Choose a file to attach")
		return
	}
	defer file.Close()

	id := newID()
	dir := filepath.Join(s.store.DataDir(), "attachments")
	part := filepath.Join(dir, id+".part")
	dst, err := os.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	head := make([]byte, 512)
	n, readErr := io.ReadFull(file, head)
	if readErr != nil && readErr != io.ErrUnexpectedEOF && readErr != io.EOF {
		dst.Close()
		os.Remove(part)
		writeErr(w, http.StatusBadRequest, "Could not read the file")
		return
	}
	if int64(n) > s.maxUpload {
		dst.Close()
		os.Remove(part)
		writeErr(w, http.StatusRequestEntityTooLarge, "That file is larger than the upload limit")
		return
	}
	if n > 0 {
		if _, err := dst.Write(head[:n]); err != nil {
			dst.Close()
			os.Remove(part)
			writeStoreErr(w, err)
			return
		}
	}
	remain := s.maxUpload - int64(n)
	rest, err := io.Copy(dst, io.LimitReader(file, remain))
	dst.Close()
	if err != nil {
		os.Remove(part)
		writeStoreErr(w, err)
		return
	}
	size := int64(n) + rest
	if size == 0 {
		os.Remove(part)
		writeErr(w, http.StatusBadRequest, "That file is empty")
		return
	}
	var extra [1]byte
	if _, err := file.Read(extra[:]); err == nil {
		os.Remove(part)
		writeErr(w, http.StatusRequestEntityTooLarge, "That file is larger than the upload limit")
		return
	}

	mimeType := http.DetectContentType(head[:n])
	if mimeType == "application/octet-stream" && header.Header.Get("Content-Type") != "" {
		ct := header.Header.Get("Content-Type")
		if i := strings.Index(ct, ";"); i >= 0 {
			ct = ct[:i]
		}
		ct = strings.TrimSpace(ct)
		if strings.Contains(ct, "/") && !strings.ContainsAny(ct, " \r\n") {
			mimeType = ct
		}
	}
	name := sanitizeFilename(header.Filename)
	att, rev, err := s.store.AddAttachment(cardID, id, name, mimeType, size, u.ID)
	if err != nil {
		os.Remove(part)
		writeStoreErr(w, err)
		return
	}
	final := filepath.Join(dir, id)
	if err := os.Rename(part, final); err != nil {
		_, _, _ = s.store.DeleteAttachment(id)
		os.Remove(part)
		writeStoreErr(w, err)
		return
	}
	s.writeRev(w, rev, map[string]any{"attachment": att})
}

func (s *Server) downloadAttachment(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	id := r.PathValue("attachmentID")
	if !store.ValidID(id) {
		writeErr(w, http.StatusNotFound, "Attachment not found")
		return
	}
	att, err := s.store.GetAttachment(id)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	if !s.allowBoard(w, u, att.BoardID) {
		return
	}
	f, err := os.Open(filepath.Join(s.store.DataDir(), "attachments", id))
	if err != nil {
		writeErr(w, http.StatusNotFound, "Attachment file is missing")
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		writeErr(w, http.StatusNotFound, "Attachment file is missing")
		return
	}
	inline := r.URL.Query().Get("download") != "1" && inlineMIME(att.Mime)
	w.Header().Set("Content-Type", att.Mime)
	w.Header().Set("Content-Disposition", contentDisposition(inline, att.Filename))
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, att.Filename, stat.ModTime(), f)
}

func (s *Server) deleteAttachment(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	id := r.PathValue("attachmentID")
	att, err := s.store.GetAttachment(id)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	if !s.allowBoard(w, u, att.BoardID) {
		return
	}
	att, rev, err := s.store.DeleteAttachment(id)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	s.removeFiles([]string{att.ID})
	s.writeRev(w, rev, nil)
}

func (s *Server) removeFiles(ids []string) {
	dir := filepath.Join(s.store.DataDir(), "attachments")
	for _, id := range ids {
		if store.ValidID(id) {
			_ = os.Remove(filepath.Join(dir, id))
		}
	}
}

// SweepAttachments removes orphaned files and interrupted uploads.
func SweepAttachments(dir string, live map[string]struct{}) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".part") || (store.ValidID(name) && !containsID(live, name)) {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

func containsID(live map[string]struct{}, id string) bool {
	_, ok := live[id]
	return ok
}

func inlineMIME(m string) bool {
	switch strings.ToLower(m) {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return true
	default:
		return false
	}
}

func sanitizeFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, name)
	if name == "" || name == "." || name == ".." {
		return "file"
	}
	if len(name) > 200 {
		name = name[len(name)-200:]
	}
	return name
}

func contentDisposition(inline bool, filename string) string {
	kind := "attachment"
	if inline {
		kind = "inline"
	}
	ascii := strings.Map(func(r rune) rune {
		if r < 32 || r > 126 || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, filename)
	if ascii == "" {
		ascii = "file"
	}
	return kind + `; filename="` + ascii + `"; filename*=UTF-8''` + url.PathEscape(filename)
}
