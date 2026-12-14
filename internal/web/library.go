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

func (s *Server) favourite(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	user := s.cfg.Auth.User(r)
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if user == nil || user.ID == "" || !s.csrfOKFor(r, "favourite") {
		http.Error(w, "Sign in again and retry", http.StatusForbidden)
		return
	}
	game, id, action := r.PathValue("game"), r.PathValue("id"), r.PostFormValue("action")
	if !model.ValidGame(game) || !idRe.MatchString(id) || (action != "add" && action != "remove") {
		http.Error(w, "Invalid favourite", http.StatusBadRequest)
		return
	}
	err := s.cfg.Store.SetFavourite(r.Context(), user.ID, game, id, action == "add")
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r, "That course")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/course/"+game+"/"+id, http.StatusSeeOther)
}

type libraryData struct {
	Reviewer              bool
	SwitchMakers          []model.Maker
	SwitchFailed          bool
	Courses               []model.Course
	Prev, Next, Maker     string
	Total                 int
	Bookmarks, LinkFailed bool
}

func (s *Server) library(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if s.cfg.Auth == nil {
		s.notFound(w, r, "Library")
		return
	}
	user := s.cfg.Auth.User(r)
	if user == nil || user.ID == "" {
		http.Redirect(w, r, "/auth/login?next=/library", http.StatusSeeOther)
		return
	}
	pg, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pg = max(1, min(pg, 1000000))
	d := libraryData{Reviewer: slices.Contains(s.cfg.ModeratorIDs, user.ID), Bookmarks: s.bookmarkEnabled()}
	var err error
	d.Courses, d.Total, err = s.cfg.Store.Search(r.Context(), store.Query{FavouriteAccount: user.ID, Limit: pageSize, Offset: (pg - 1) * pageSize})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if pg > 1 {
		d.Prev = pageURL("/library", url.Values{}, pg-1)
	}
	if pg*pageSize < d.Total {
		d.Next = pageURL("/library", url.Values{}, pg+1)
	}
	if s.cfg.Link != nil {
		identity, err := s.cfg.Link.Identity(r.Context(), user.ID)
		if err != nil {
			d.LinkFailed = true
		} else if identity.PID > 0 {
			id := strconv.FormatInt(identity.PID, 10)
			if _, err := s.cfg.Store.Maker(r.Context(), model.SMM1, id); err == nil {
				d.Maker = id
			} else if !errors.Is(err, store.ErrNotFound) {
				d.LinkFailed = true
			}
		}
	}
	if cl := s.cfg.Upstream[model.SMM2]; cl != nil {
		ids, err := cl.LinkedMakers(r.Context(), user.ID)
		if err != nil {
			d.SwitchFailed = true
		} else {
			for _, id := range ids {
				m, err := s.cfg.Store.Maker(r.Context(), model.SMM2, id)
				if err == nil {
					d.SwitchMakers = append(d.SwitchMakers, m)
				} else if !errors.Is(err, store.ErrNotFound) {
					d.SwitchFailed = true
				}
			}
		}
	}
	s.render(w, r, "library", http.StatusOK, page{Title: "Your library", NoIndex: true, Data: d})
}
