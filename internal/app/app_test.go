package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"momodex-api/internal/core"
	"momodex-api/internal/pkg/dbtest"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

const spotJSON = `{"name":"Test Momo","address":"Patan","latitude":27.7,"longitude":85.3,"specialty_type":"Jhol","momo_types":["C-Momo"],"meat_types":["Buff"],"official_score":4,"official_achar":4,"official_size":4,"official_value":4,"official_notes":"good"}`

type site struct {
	t  *testing.T
	db *gorm.DB
	r  *gin.Engine
}

func newSite(t *testing.T) *site {
	gin.SetMode(gin.TestMode)
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("ALLOWED_ORIGINS", "https://momodex.example")
	db := dbtest.New(t)
	return &site{t, db, SetupRouter(db, nil)}
}

func session(id, secret string, exp time.Duration) string {
	s, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": id, "exp": time.Now().Add(exp).Unix()}).SignedString([]byte(secret))
	return s
}

// person adds an account and returns it with its session.
func (s *site) person(name, role string) (core.User, string) {
	u := core.User{Username: name, Email: name + "@example.com", GoogleID: name, Role: role}
	if err := s.db.Create(&u).Error; err != nil {
		s.t.Fatal(err)
	}
	return u, session(u.ID, "test-secret", time.Hour)
}

func (s *site) call(method, path, body, token, origin string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "momodex_session", Value: token})
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	s.r.ServeHTTP(w, req)
	return w
}

func (s *site) spot(admin, name string) core.MomoSpot {
	w := s.call("POST", "/spots", strings.Replace(spotJSON, "Test Momo", name, 1), admin, "")
	var out struct{ Data core.MomoSpot }
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 201 {
		s.t.Fatalf("add spot: %d %s", w.Code, w.Body)
	}
	return out.Data
}

func (s *site) reload(id string) core.MomoSpot {
	var spot core.MomoSpot
	if err := s.db.Where("id = ?", id).First(&spot).Error; err != nil {
		s.t.Fatal(err)
	}
	return spot
}

func rate(score float64) string { return fmt.Sprintf(`{"score":%g,"comment":"ok"}`, score) }

func TestSessionsAndRoles(t *testing.T) {
	s := newSite(t)
	admin, adminToken := s.person("critic", "admin")
	_, userToken := s.person("eater", "user")

	for _, tc := range []struct {
		name, method, path, body, token, origin string
		want                                    int
	}{
		{"demo login is gone", "POST", "/auth/demo-login", `{"email":"critic@example.com","name":"x","role":"admin"}`, "", "", 404},
		{"no session", "POST", "/spots", spotJSON, "", "", 401},
		{"old built-in secret", "POST", "/spots", spotJSON, session(admin.ID, "momodex-super-secret-jwt-key-2026", time.Hour), "", 401},
		{"expired session", "POST", "/spots", spotJSON, session(admin.ID, "test-secret", -time.Hour), "", 401},
		{"deleted account", "GET", "/auth/me", "", session("00000000-0000-0000-0000-000000000000", "test-secret", time.Hour), "", 401},
		{"user cannot add a spot", "POST", "/spots", spotJSON, userToken, "", 403},
		{"user cannot search places", "GET", "/places?q=patan", "", userToken, "", 403},
		{"other sites are refused", "POST", "/spots", spotJSON, adminToken, "https://evil.example", 403},
		{"admin adds a spot", "POST", "/spots", spotJSON, adminToken, "https://momodex.example", 201},
		{"found by slug", "GET", "/spots/test-momo", "", "", "", 200},
		{"unknown spot", "GET", "/spots/nope", "", "", "", 404},
		{"me", "GET", "/auth/me", "", userToken, "", 200},
		{"notifications need an account", "GET", "/notifications/push/config", "", "", "", 401},
		{"notifications are off without Firebase", "GET", "/notifications", "", userToken, "", 503},
		{"short place search", "GET", "/places?q=a", "", adminToken, "", 400},
	} {
		if w := s.call(tc.method, tc.path, tc.body, tc.token, tc.origin); w.Code != tc.want {
			t.Errorf("%s: got %d, want %d (%s)", tc.name, w.Code, tc.want, w.Body)
		}
	}

	// Losing the role takes effect on the next request, not when the session ends.
	s.db.Model(&admin).Update("role", "user")
	if w := s.call("POST", "/spots", spotJSON, adminToken, ""); w.Code != 403 {
		t.Errorf("former admin: got %d, want 403", w.Code)
	}
}

func TestRatings(t *testing.T) {
	s := newSite(t)
	_, admin := s.person("critic", "admin")
	_, a := s.person("a", "user")
	_, b := s.person("b", "user")
	spot := s.spot(admin, "Test Momo")
	path := "/spots/" + spot.ID + "/ratings"

	for body, want := range map[string]int{rate(5.1): 400, rate(-1): 400, `{"comment":"x"}`: 400, `{"score":3,"comment":"  "}`: 400} {
		if w := s.call("POST", path, body, a, ""); w.Code != want {
			t.Errorf("%s: got %d, want %d", body, w.Code, want)
		}
	}
	if w := s.call("POST", path, rate(4), "", ""); w.Code != 401 {
		t.Errorf("signed out: %d", w.Code)
	}

	// A double tap: exactly one gets through.
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() { defer wg.Done(); codes[i] = s.call("POST", path, rate(0), a, "").Code }()
	}
	wg.Wait()
	if codes[0]+codes[1] != 201+409 {
		t.Fatalf("double tap: %v", codes)
	}
	s.call("POST", path, rate(5), b, "")
	if got := s.reload(spot.ID); got.AudienceScore != 2.5 || got.TotalAudienceCount != 2 {
		t.Errorf("average of 0 and 5: %v from %d", got.AudienceScore, got.TotalAudienceCount)
	}

	// Another day, person a rates again: the old rating stays, only the new one counts.
	s.db.Exec("UPDATE ratings SET created_at = created_at - interval '2 days' WHERE score = 0")
	if w := s.call("POST", path, rate(4), a, ""); w.Code != 201 {
		t.Fatalf("rating again: %d %s", w.Code, w.Body)
	}
	if got := s.reload(spot.ID); got.AudienceScore != 4.5 || got.TotalAudienceCount != 2 {
		t.Errorf("only the newest counts: %v from %d", got.AudienceScore, got.TotalAudienceCount)
	}
	var list struct {
		Data struct {
			Items   []core.Rating
			HasMore bool `json:"has_more"`
		}
	}
	json.Unmarshal(s.call("GET", path, "", "", "").Body.Bytes(), &list)
	items := list.Data.Items
	if len(items) != 3 || list.Data.HasMore || items[0].UserName != "a" || items[0].ReplacedAt != nil || items[2].ReplacedAt == nil || items[2].Score != 0 {
		t.Errorf("history: %+v", list)
	}
}

func TestReviews(t *testing.T) {
	s := newSite(t)
	_, admin := s.person("critic", "admin")
	_, user := s.person("eater", "user")
	spot := s.spot(admin, "Test Momo")
	if spot.OfficialScore != 4 || spot.SpecialtyType != "Jhol" || len(spot.MomoTypes) != 1 {
		t.Fatalf("spot lost data: %+v", spot)
	}
	path := "/spots/" + spot.ID + "/reviews"
	review := func(score float64, day string) string {
		return fmt.Sprintf(`{"score":%g,"achar":3,"size":3,"value":3,"notes":"n%g","reason":"Quality Dropped","visited_on":"%s"}`, score, score, day)
	}
	tomorrow := core.Today().AddDate(0, 0, 1).Format(time.DateOnly)
	for _, tc := range []struct {
		body, token string
		want        int
	}{{review(2, ""), user, 403}, {review(9, ""), admin, 400}, {review(2, tomorrow), admin, 400}, {review(1, "2020-01-01"), admin, 201}} {
		if w := s.call("POST", path, tc.body, tc.token, ""); w.Code != tc.want {
			t.Errorf("%s: got %d, want %d", tc.body, w.Code, tc.want)
		}
	}
	if got := s.reload(spot.ID); got.OfficialScore != 4 {
		t.Errorf("an older visit must not become the score: %v", got.OfficialScore)
	}
	s.call("POST", path, review(2.5, ""), admin, "")
	if got := s.reload(spot.ID); got.OfficialScore != 2.5 || got.OfficialNotes != "n2.5" {
		t.Errorf("the newest visit is the score: %v %q", got.OfficialScore, got.OfficialNotes)
	}
	var out struct{ Data core.MomoSpot }
	json.Unmarshal(s.call("GET", "/spots/"+spot.ID, "", "", "").Body.Bytes(), &out)
	if r := out.Data.Reviews; len(r) != 3 || r[0].Score != 2.5 || r[2].Score != 1 {
		t.Errorf("history order: %+v", r)
	}
}

func TestListing(t *testing.T) {
	s := newSite(t)
	_, admin := s.person("critic", "admin")
	loved, few := s.spot(admin, "Loved"), s.spot(admin, "Few 100%")
	for i := 0; i < 3; i++ {
		_, who := s.person(fmt.Sprint("p", i), "user")
		s.call("POST", "/spots/"+loved.ID+"/ratings", rate(4), who, "")
		if i < 2 {
			s.call("POST", "/spots/"+few.ID+"/ratings", rate(5), who, "")
		}
	}
	for query, want := range map[string]string{
		"sort=audience_desc":              "Loved",
		"sort=audience_desc&search=patan": "Loved,Few 100%",
		"search=few":                      "Few 100%",
		"search=%25":                      "Few 100%",
		"specialty=c-momo&sort=newest":    "Few 100%,Loved",
		"specialty=chicken":               "",
	} {
		var out struct{ Data []core.MomoSpot }
		json.Unmarshal(s.call("GET", "/spots?"+query, "", "", "").Body.Bytes(), &out)
		names := []string{}
		for _, x := range out.Data {
			names = append(names, x.Name)
		}
		if got := strings.Join(names, ","); got != want {
			t.Errorf("%s: got %q, want %q", query, got, want)
		}
	}
}
