package web

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/openpak/mario-maker/internal/model"
	"github.com/openpak/mario-maker/internal/store"
)

func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	u := s.cfg.Auth.User(r)
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if u == nil || len(s.cfg.ModeratorIDs) == 0 || !s.csrfOKFor(r, "report") {
		http.Error(w, "Sign in again and retry", 403)
		return
	}
	game, id, reason := r.PathValue("game"), r.PathValue("id"), r.PostFormValue("reason")
	if !model.ValidGame(game) || !idRe.MatchString(id) || !slices.Contains([]string{"Offensive content", "Spam", "Misleading listing", "Broken course"}, reason) {
		http.Error(w, "Invalid report", 400)
		return
	}
	if !s.limit.allow("report:" + u.ID) {
		http.Error(w, "Please wait before reporting again", 429)
		return
	}
	err := s.cfg.Store.ReportCourse(r.Context(), game, id, u.ID, reason)
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r, "That course")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/course/"+game+"/"+id+"?reported=1", 303)
}

type reviewData struct {
	Reports          []store.Report
	Reviews          []store.Review
	CSRF, Prev, Next string
}

func (s *Server) review(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	u := s.cfg.Auth.User(r)
	if u == nil || !slices.Contains(s.cfg.ModeratorIDs, u.ID) {
		http.Error(w, "Moderator access required", 403)
		return
	}
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if !s.csrfOKFor(r, "review") {
			http.Error(w, "Sign in again and retry", 403)
			return
		}
		last, _ := strconv.ParseInt(r.PostFormValue("last"), 10, 64)
		game, id := r.PostFormValue("game"), r.PostFormValue("id")
		if !model.ValidGame(game) || !idRe.MatchString(id) || last <= 0 {
			http.Error(w, "Invalid course", 400)
			return
		}
		err := s.cfg.Store.ReviewCourse(r.Context(), game, id, u.ID, r.PostFormValue("decision"), last)
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "Review changed. Reload the queue.", 409)
			return
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		http.Redirect(w, r, "/admin/courses", 303)
		return
	}
	n, _ := strconv.Atoi(r.URL.Query().Get("page"))
	n = min(max(n, 1), 1000000)
	reports, reviews, err := s.cfg.Store.Reports(r.Context(), (n-1)*50)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d := reviewData{Reports: reports, Reviews: reviews, CSRF: s.csrfFor(r, "review")}
	if len(reports) > 50 {
		d.Reports = reports[:50]
		d.Next = pageURL("/admin/courses", url.Values{}, n+1)
	}
	if n > 1 {
		d.Prev = pageURL("/admin/courses", url.Values{}, n-1)
	}
	s.render(w, r, "reports", 200, page{Title: "Course reports", NoIndex: true, Data: d})
}
