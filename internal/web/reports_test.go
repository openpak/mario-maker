package web_test

import (
	"context"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/openpak/mario-maker/internal/auth"
	"github.com/openpak/mario-maker/internal/model"
	"github.com/openpak/mario-maker/internal/testutil"
	"github.com/openpak/mario-maker/internal/web"
)

func TestCourseModeration(t *testing.T) {
	ctx := context.Background()
	st := testutil.DB(t)
	populate(t, st)
	au := auth.New(auth.Config{PublicURL: "https://maker.test", InternalURL: "http://unused.test", Secret: "s", SessionKey: strings.Repeat("x", 32)})
	cookie := func(id string) string { return au.SessionCookie(auth.User{ID: id, DisplayName: "Player"}).String() }
	a, b, mod := cookie("one"), cookie("two"), cookie("staff")
	srv, err := web.New(web.Config{Store: st, Auth: au, ModeratorIDs: []string{"staff"}, SessionCookie: auth.CookieName})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()
	const id = "ABC-DEF-GH1"
	const course = "/course/smm2/" + id
	const report = "/report/smm2/" + id
	const queue = "/admin/courses"
	post := func(path, ck string, values url.Values, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", path, strings.NewReader(values.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Cookie", ck)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s got %d want %d", path, w.Code, want)
		}
	}
	if code, _, _ := get(h, queue, "Cookie", a); code != 403 {
		t.Fatalf("queue got %d", code)
	}
	token := func(path, ck, action string) string {
		t.Helper()
		code, body, hdr := get(h, path, "Cookie", ck)
		re := regexp.MustCompile(`(?s)action="` + regexp.QuoteMeta(action) + `".*?name="csrf" value="([a-f0-9]+)"`)
		m := re.FindStringSubmatch(body)
		if code != 200 || m == nil || hdr.Get("Cache-Control") != "private, no-store" {
			t.Fatalf("form %s got %d", path, code)
		}
		return m[1]
	}
	v := url.Values{"csrf": {token(course, a, report)}, "reason": {"Spam"}}
	post(report, b, v, 403)
	post(report, a, v, 303)
	post(report, a, v, 303)
	rows, _, err := st.Reports(ctx, 0)
	if err != nil || len(rows) != 1 || rows[0].Pending != 1 {
		t.Fatalf("repeat report %v %v", rows, err)
	}
	review := url.Values{"csrf": {token(queue, mod, queue)}, "game": {"smm2"}, "id": {id}, "decision": {"hide"}, "last": {strconv.FormatInt(rows[0].LastID, 10)}}
	post(queue, a, review, 403)
	v.Set("csrf", token(course, b, report))
	post(report, b, v, 303)
	post(queue, mod, review, 409)
	rows, _, err = st.Reports(ctx, 0)
	if err != nil || len(rows) != 1 || rows[0].Pending != 2 {
		t.Fatalf("second report %v %v", rows, err)
	}
	review.Set("last", strconv.FormatInt(rows[0].LastID, 10))
	post(queue, mod, review, 303)
	if err := st.UpsertCourses(ctx, []model.Course{{Game: "smm2", ID: id, Name: "Race"}}); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := get(h, course); code != 404 {
		t.Fatalf("hidden listing %d", code)
	}
	if _, body, _ := get(h, "/browse?q=Race"); strings.Contains(body, course) {
		t.Fatal("hidden course in search")
	}
	post(queue, mod, review, 409)
	review.Set("decision", "restore")
	post(queue, mod, review, 303)
	if code, _, _ := get(h, course); code != 200 {
		t.Fatalf("restore %d", code)
	}
	if _, err := st.EraseAccount(ctx, "staff", nil); err != nil {
		t.Fatal(err)
	}
	rows, log, err := st.Reports(ctx, 0)
	if err != nil || len(rows) != 0 || len(log) != 2 || log[0].Decision != "restore" || log[0].Reviewer != "Deleted account" {
		t.Fatalf("audit %v %v %v", rows, log, err)
	}
}
