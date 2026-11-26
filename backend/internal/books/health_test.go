package books

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"testing"
)

func TestProgressReward(t *testing.T) {
	for _, tc := range []struct {
		name           string
		previous, next int
		want           int
	}{
		{"10 to 20 is progress", 10, 20, rewardProgress},
		{"20 to 20 is nothing", 20, 20, 0},
		{"50 to 30 is nothing", 50, 30, 0},
		{"90 to 100 finishes, no double reward", 90, 100, rewardFinish},
		{"0 to 100 finishes", 0, 100, rewardFinish},
		{"100 to 100 is nothing", 100, 100, 0},
		{"100 to 80 is nothing", 100, 80, 0},
		{"0 to 1 is progress", 0, 1, rewardProgress},
	} {
		if got := progressReward(tc.previous, tc.next); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}

func body(status string, progress int, extra string) string {
	return `{"name":"Dune","author":"FH","status":"` + status + `","progress":` + strconv.Itoa(progress) + extra + `}`
}

func TestCreateAwardsHalfAPoint(t *testing.T) {
	health := &fakeHealth{}
	api := testAPIWithHealth(&fakeSearcher{}, allowAll{}, health)
	mustCreate(t, api, "7", body("reading", 10, ""))
	if want := []award{{7, "books", 1}}; !slices.Equal(health.awards, want) {
		t.Fatalf("awards = %+v, want %+v", health.awards, want)
	}
}

func TestReplaceRewardMatrix(t *testing.T) {
	for _, tc := range []struct {
		name       string
		startBody  string
		putBody    string
		wantPoints int // 0 = no award at all
	}{
		{"progress 10 to 20", body("reading", 10, ""), body("reading", 20, ""), 2},
		{"progress 20 to 20", body("reading", 20, ""), body("reading", 20, ""), 0},
		{"progress 50 to 30", body("reading", 50, ""), body("reading", 30, ""), 0},
		{"90 to 100 is finishing, +4 not +6", body("reading", 90, ""), body("reading", 100, ""), 4},
		{"reading 10 to finished (status forces 100)", body("reading", 10, ""), body("finished", 0, ""), 4},
		{"to_read to finished", body("to_read", 0, ""), body("finished", 0, ""), 4},
		{"already finished stays finished", body("finished", 0, ""), body("finished", 0, ""), 0},
		{"finished back to reading 40", body("finished", 0, ""), body("reading", 40, ""), 0},
		{"rating only", body("reading", 50, ""), body("reading", 50, `,"rating":4.5`), 0},
		{"rename only", body("reading", 50, ""), `{"name":"Other","author":"FH","status":"reading","progress":50}`, 0},
		{"to_read forces progress 0", body("reading", 50, ""), body("to_read", 90, ""), 0},
		{"to_read to reading 25", body("to_read", 0, ""), body("reading", 25, ""), 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			health := &fakeHealth{}
			api := testAPIWithHealth(&fakeSearcher{}, allowAll{}, health)
			book := mustCreate(t, api, "1", tc.startBody)
			health.awards = nil // ignore the creation reward

			rec := do(t, api, "1", http.MethodPut, "/api/books/"+strconv.FormatInt(book.ID, 10), tc.putBody)
			if rec.Code != http.StatusOK {
				t.Fatalf("put: %d %s", rec.Code, rec.Body)
			}
			var want []award
			if tc.wantPoints > 0 {
				want = []award{{1, "books", tc.wantPoints}}
			}
			if !slices.Equal(health.awards, want) {
				t.Fatalf("awards = %+v, want %+v", health.awards, want)
			}
		})
	}
}

func TestOtherRequestsAwardNothing(t *testing.T) {
	health := &fakeHealth{}
	api := testAPIWithHealth(&fakeSearcher{}, allowAll{}, health)
	book := mustCreate(t, api, "1", body("reading", 10, ""))
	health.awards = nil
	path := "/api/books/" + strconv.FormatInt(book.ID, 10)

	steps := []struct {
		user, method, path, body string
		code                     int
	}{
		{"1", http.MethodGet, path, "", 200},
		{"1", http.MethodGet, "/api/books", "", 200},
		{"1", http.MethodPost, "/api/books", `{"name":""}`, 400}, // invalid create
		{"1", http.MethodPost, "/api/books", `{"name":`, 400},    // malformed
		{"1", http.MethodPut, path, `{"name":"","author":"A","status":"reading","progress":90}`, 400},
		{"1", http.MethodPut, "/api/books/999", body("reading", 90, ""), 404}, // missing book
		{"1", http.MethodPut, "/api/books/abc", body("reading", 90, ""), 404},
		{"2", http.MethodPut, path, body("reading", 90, ""), 404}, // someone else's book
		{"1", http.MethodDelete, path, "", 204},
		{"1", http.MethodDelete, path, "", 404},
	}
	for _, s := range steps {
		if rec := do(t, api, s.user, s.method, s.path, s.body); rec.Code != s.code {
			t.Fatalf("%s %s = %d, want %d (%s)", s.method, s.path, rec.Code, s.code, rec.Body)
		}
	}
	if len(health.awards) != 0 {
		t.Fatalf("unexpected awards: %+v", health.awards)
	}
}

func TestRewardsAreAttributedToTheCallingUser(t *testing.T) {
	health := &fakeHealth{}
	api := testAPIWithHealth(&fakeSearcher{}, allowAll{}, health)
	mustCreate(t, api, "1", body("to_read", 0, ""))
	mustCreate(t, api, "2", body("to_read", 0, ""))
	if want := []award{{1, "books", 1}, {2, "books", 1}}; !slices.Equal(health.awards, want) {
		t.Fatalf("awards = %+v, want %+v", health.awards, want)
	}
}

func TestAwardFailureDoesNotFailTheRequest(t *testing.T) {
	api := testAPIWithHealth(&fakeSearcher{}, allowAll{}, &fakeHealth{err: errors.New("db down")})

	book := mustCreate(t, api, "1", body("reading", 10, "")) // 201 despite the failure
	rec := do(t, api, "1", http.MethodPut, "/api/books/"+strconv.FormatInt(book.ID, 10), body("reading", 60, ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	if got := decode[Book](t, rec); got.Progress != 60 {
		t.Fatalf("book = %+v", got)
	}
}
