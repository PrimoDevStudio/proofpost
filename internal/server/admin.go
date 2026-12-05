package server

import (
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/primodevstudio/proofpost/internal/csvimport"
	"github.com/primodevstudio/proofpost/internal/store"
)

func (s *Server) listSpaces(w http.ResponseWriter, r *http.Request) {
	spaces, err := s.Store.Spaces(r.Context())
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, spaces)
}

func (s *Server) createSpace(w http.ResponseWriter, r *http.Request) {
	var in store.Space
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		s.writeStoreError(w, store.ValidationError{"name": "Add a name."})
		return
	}
	in.AllowVideo = true
	sp, err := s.Store.CreateSpace(r.Context(), in)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sp)
}

func (s *Server) space(w http.ResponseWriter, r *http.Request) (store.Space, bool) {
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "Not found.")
		return store.Space{}, false
	}
	sp, err := s.Store.Space(r.Context(), id)
	if err != nil {
		s.writeStoreError(w, err)
		return sp, false
	}
	return sp, true
}

func (s *Server) getSpace(w http.ResponseWriter, r *http.Request) {
	sp, ok := s.space(w, r)
	if !ok {
		return
	}
	counts, err := s.Store.StatusCounts(r.Context(), sp.ID)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"space": sp, "counts": counts, "consentText": sp.ConsentText()})
}

func (s *Server) updateSpace(w http.ResponseWriter, r *http.Request) {
	sp, ok := s.space(w, r)
	if !ok {
		return
	}
	in := sp
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	in.ID = sp.ID
	fields := store.ValidationError{}
	if strings.TrimSpace(in.Name) == "" {
		fields["name"] = "Add a name."
	}
	if store.Slugify(in.Slug) == "" {
		fields["slug"] = "Use letters and numbers."
	}
	if in.MaxVideoSeconds < 15 || in.MaxVideoSeconds > 300 {
		fields["maxVideoSeconds"] = "Pick between 15 and 300 seconds."
	}
	if len(fields) > 0 {
		s.writeStoreError(w, fields)
		return
	}
	updated, err := s.Store.UpdateSpace(r.Context(), in)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) listTestimonials(w http.ResponseWriter, r *http.Request) {
	sp, ok := s.space(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	list, err := s.Store.Testimonials(r.Context(), sp.ID, store.Filter{
		Status: q.Get("status"), Tag: q.Get("tag"), Query: q.Get("q"), Offset: offset, Limit: limit,
	})
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	counts, err := s.Store.StatusCounts(r.Context(), sp.ID)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "counts": counts})
}

func (s *Server) listTags(w http.ResponseWriter, r *http.Request) {
	sp, ok := s.space(w, r)
	if !ok {
		return
	}
	tags, err := s.Store.Tags(r.Context(), sp.ID)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tags)
}

func (s *Server) testimonial(w http.ResponseWriter, r *http.Request) (store.Testimonial, bool) {
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "Not found.")
		return store.Testimonial{}, false
	}
	t, err := s.Store.Testimonial(r.Context(), id)
	if err != nil {
		s.writeStoreError(w, err)
		return t, false
	}
	return t, true
}

func (s *Server) getTestimonial(w http.ResponseWriter, r *http.Request) {
	if t, ok := s.testimonial(w, r); ok {
		writeJSON(w, http.StatusOK, t)
	}
}

func (s *Server) setStatus(w http.ResponseWriter, r *http.Request) {
	t, ok := s.testimonial(w, r)
	if !ok {
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	t, err := s.Store.SetStatus(r.Context(), t.ID, in.Status)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) patchTestimonial(w http.ResponseWriter, r *http.Request) {
	t, ok := s.testimonial(w, r)
	if !ok {
		return
	}
	var in struct {
		Featured *bool     `json:"featured"`
		Tags     *[]string `json:"tags"`
		Widgets  *[]int64  `json:"widgets"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	t, err := s.Store.PatchTestimonial(r.Context(), t.ID, store.Patch{Featured: in.Featured, Tags: in.Tags, Widgets: in.Widgets})
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) deleteTestimonial(w http.ResponseWriter, r *http.Request) {
	t, ok := s.testimonial(w, r)
	if !ok {
		return
	}
	if _, err := s.Store.DeleteTestimonial(r.Context(), t.ID); err != nil {
		s.writeStoreError(w, err)
		return
	}
	s.Media.Remove(t.VideoFile, t.PosterFile)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listRequests(w http.ResponseWriter, r *http.Request) {
	sp, ok := s.space(w, r)
	if !ok {
		return
	}
	list, err := s.Store.Requests(r.Context(), sp.ID)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createRequest(w http.ResponseWriter, r *http.Request) {
	sp, ok := s.space(w, r)
	if !ok {
		return
	}
	var in struct {
		Label   string `json:"label"`
		Heading string `json:"heading"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	in.Label = strings.TrimSpace(in.Label)
	if in.Label == "" {
		s.writeStoreError(w, store.ValidationError{"label": "Name the job or service, for example \"Boiler service\"."})
		return
	}
	req, err := s.Store.CreateRequest(r.Context(), sp.ID, in.Label, strings.TrimSpace(in.Heading))
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) deleteRequest(w http.ResponseWriter, r *http.Request) {
	sp, ok := s.space(w, r)
	if !ok {
		return
	}
	rid, ok := pathID(r, "rid")
	if !ok {
		writeError(w, http.StatusNotFound, "Not found.")
		return
	}
	if err := s.Store.DeleteRequest(r.Context(), sp.ID, rid); err != nil {
		s.writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listWidgets(w http.ResponseWriter, r *http.Request) {
	sp, ok := s.space(w, r)
	if !ok {
		return
	}
	list, err := s.Store.Widgets(r.Context(), sp.ID)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createWidget(w http.ResponseWriter, r *http.Request) {
	sp, ok := s.space(w, r)
	if !ok {
		return
	}
	in := store.Widget{Kind: store.WidgetWall, AutoAdd: true, Settings: store.DefaultWidgetSettings()}
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	in.SpaceID = sp.ID
	wd, err := s.Store.CreateWidget(r.Context(), in)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, wd)
}

func (s *Server) widget(w http.ResponseWriter, r *http.Request) (store.Widget, bool) {
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "Not found.")
		return store.Widget{}, false
	}
	wd, err := s.Store.Widget(r.Context(), id)
	if err != nil {
		s.writeStoreError(w, err)
		return wd, false
	}
	return wd, true
}

func (s *Server) getWidget(w http.ResponseWriter, r *http.Request) {
	if wd, ok := s.widget(w, r); ok {
		writeJSON(w, http.StatusOK, wd)
	}
}

func (s *Server) updateWidget(w http.ResponseWriter, r *http.Request) {
	wd, ok := s.widget(w, r)
	if !ok {
		return
	}
	in := wd
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	in.ID, in.SpaceID, in.Token = wd.ID, wd.SpaceID, wd.Token
	updated, err := s.Store.UpdateWidget(r.Context(), in)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteWidget(w http.ResponseWriter, r *http.Request) {
	wd, ok := s.widget(w, r)
	if !ok {
		return
	}
	if err := s.Store.DeleteWidget(r.Context(), wd.ID); err != nil {
		s.writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listImports(w http.ResponseWriter, r *http.Request) {
	sp, ok := s.space(w, r)
	if !ok {
		return
	}
	list, err := s.Store.Imports(r.Context(), sp.ID)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// importCSV reads an uploaded export. With ?preview=1 it only reports what
// would be imported.
func (s *Server) importCSV(w http.ResponseWriter, r *http.Request) {
	sp, ok := s.space(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20)
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Choose a CSV file under 5 MB.")
		return
	}
	defer file.Close()

	res, err := csvimport.Parse(file)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, capitalise(err.Error())+".")
		return
	}

	preview := make([]map[string]any, 0, 5)
	for i, row := range res.Rows {
		if i == 5 {
			break
		}
		preview = append(preview, map[string]any{"line": row.Line, "name": row.Name, "body": row.Body, "rating": row.Rating, "location": row.Location})
	}
	report := map[string]any{
		"rows":          len(res.Rows),
		"skipped":       res.Skipped,
		"consentColumn": res.ConsentColumn,
		"preview":       preview,
	}
	if r.URL.Query().Get("preview") == "1" {
		writeJSON(w, http.StatusOK, report)
		return
	}
	if len(res.Rows) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "No rows with consent to import.")
		return
	}

	rows := make([]store.ImportRow, len(res.Rows))
	for i, row := range res.Rows {
		rows[i] = store.ImportRow(row)
	}
	im, err := s.Store.ImportRows(r.Context(), sp.ID, filepath.Base(header.Filename), res.ConsentColumn, rows, len(res.Skipped))
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	report["import"] = im
	writeJSON(w, http.StatusCreated, report)
}

func capitalise(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
