package mindfulness

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const typesPath = "/api/mindfulness-types"

func TestDefaultsAreSeededOnFirstList(t *testing.T) {
	env := newEnv(&fakeHealth{})
	rec := do(t, env.api, "1", http.MethodGet, typesPath, "")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	items := decode[typeListResponse](t, rec).Items

	var got []TypeDraft
	for _, ty := range items {
		got = append(got, TypeDraft{ty.Name, ty.Kind, ty.Icon})
		if ty.SessionCount != 0 || ty.CreatedAt.IsZero() || ty.ID == 0 {
			t.Errorf("type = %+v", ty)
		}
	}
	if !slices.Equal(got, DefaultTypes) {
		t.Fatalf("types = %+v, want the defaults in order", got)
	}
	if !slices.IsSortedFunc(items, func(a, b Type) int { return int(a.ID - b.ID) }) {
		t.Error("types must be ordered by id")
	}
}

func TestDefaultsAreSeededExactlyOnce(t *testing.T) {
	env := newEnv(&fakeHealth{})
	for range 3 {
		listTypes(t, env.api, "1")
	}
	if got := len(listTypes(t, env.api, "1")); got != len(DefaultTypes) {
		t.Fatalf("types = %d, want %d", got, len(DefaultTypes))
	}
	// Another user gets their own copy.
	if got := len(listTypes(t, env.api, "2")); got != len(DefaultTypes) {
		t.Fatalf("user 2 types = %d", got)
	}
}

func TestDeletedDefaultsNeverComeBack(t *testing.T) {
	env := newEnv(&fakeHealth{})
	meditation := typeNamed(t, env.api, "1", "Meditation")
	if rec := do(t, env.api, "1", http.MethodDelete, typesPath+"/"+strconv.FormatInt(meditation.ID, 10), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", rec.Code)
	}
	if got := len(listTypes(t, env.api, "1")); got != len(DefaultTypes)-1 {
		t.Fatalf("types = %d, want one less", got)
	}

	// Even after deleting everything, nothing is re-created.
	for _, ty := range listTypes(t, env.api, "1") {
		do(t, env.api, "1", http.MethodDelete, typesPath+"/"+strconv.FormatInt(ty.ID, 10), "")
	}
	if got := listTypes(t, env.api, "1"); len(got) != 0 {
		t.Fatalf("types = %+v, want none", got)
	}
}

func TestFirstCallBeingCreateStillSeedsOnceAndCountsTowardsCap(t *testing.T) {
	env := newEnv(&fakeHealth{})
	mustCreateType(t, env.api, "1", `{"name":"Yoga","kind":"positive"}`)
	items := listTypes(t, env.api, "1")
	if len(items) != len(DefaultTypes)+1 {
		t.Fatalf("types = %d, want defaults + 1", len(items))
	}
	if env.store.seedRuns != 1 {
		t.Fatalf("seed runs = %d", env.store.seedRuns)
	}
}

func TestConcurrentFirstAccessSeedsOnce(t *testing.T) {
	env := newEnv(&fakeHealth{})
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i%2 == 0 {
				do(t, env.api, "1", http.MethodGet, typesPath, "")
			} else {
				do(t, env.api, "1", http.MethodPost, typesPath, fmt.Sprintf(`{"name":"Custom %d","kind":"positive"}`, i))
			}
		}()
	}
	wg.Wait()

	defaults := 0
	for _, ty := range env.store.types {
		for _, d := range DefaultTypes {
			if ty.Name == d.Name {
				defaults++
			}
		}
	}
	if defaults != len(DefaultTypes) || env.store.seedRuns != 1 {
		t.Fatalf("defaults = %d, seed runs = %d", defaults, env.store.seedRuns)
	}
}

func TestCreateTypeAndDefaultIcon(t *testing.T) {
	env := newEnv(&fakeHealth{})
	rec := do(t, env.api, "1", http.MethodPost, typesPath, `{"name":"  Journaling  ","kind":"positive"}`)
	if rec.Code != http.StatusCreated || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	ty := decode[Type](t, rec)
	if ty.Name != "Journaling" || ty.Kind != KindPositive || ty.Icon != "heart" || ty.SessionCount != 0 || ty.ID == 0 || ty.CreatedAt.IsZero() {
		t.Fatalf("type = %+v", ty)
	}

	got := mustCreateType(t, env.api, "1", `{"name":"Doomscrolling","kind":"negative","icon":"cloud"}`)
	if got.Kind != KindNegative || got.Icon != "cloud" {
		t.Fatalf("type = %+v", got)
	}
	// An explicit null icon also means the default.
	if got := mustCreateType(t, env.api, "1", `{"name":"Nap","kind":"positive","icon":null}`); got.Icon != "heart" {
		t.Fatalf("icon = %q", got.Icon)
	}
}

func TestTypeValidationMatrix(t *testing.T) {
	env := newEnv(&fakeHealth{})
	for _, tc := range []struct {
		name, body string
		code       int
		field      string
	}{
		{"missing name", `{"kind":"positive"}`, 400, "name"},
		{"empty name", `{"name":"","kind":"positive"}`, 400, "name"},
		{"blank name", `{"name":"   ","kind":"positive"}`, 400, "name"},
		{"name too long", `{"name":"` + strings.Repeat("a", 61) + `","kind":"positive"}`, 400, "name"},
		{"multibyte name too long", `{"name":"` + strings.Repeat("é", 61) + `","kind":"positive"}`, 400, "name"},
		{"missing kind", `{"name":"X"}`, 400, "kind"},
		{"bad kind", `{"name":"X","kind":"neutral"}`, 400, "kind"},
		{"wrong case kind", `{"name":"X","kind":"Positive"}`, 400, "kind"},
		{"bad icon", `{"name":"X","kind":"positive","icon":"rocket"}`, 400, "icon"},
		{"empty icon", `{"name":"X","kind":"positive","icon":""}`, 400, "icon"},
		{"all invalid", `{"name":"","kind":"x","icon":"y"}`, 400, "icon"},
		{"unknown field", `{"name":"X","kind":"positive","user_id":2}`, 400, ""},
		{"malformed", `{"name":`, 400, ""},
		{"too large", `{"name":"` + strings.Repeat("x", 3<<10) + `"}`, 413, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, env.api, "1", http.MethodPost, typesPath, tc.body)
			if rec.Code != tc.code {
				t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
			}
			body := decode[errorBody](t, rec)
			if body.Error == "" {
				t.Error("missing error message")
			}
			if tc.field != "" && body.Fields[tc.field] == "" {
				t.Errorf("fields = %v, want %q", body.Fields, tc.field)
			}
		})
	}

	// Boundaries that are accepted.
	mustCreateType(t, env.api, "1", `{"name":"`+strings.Repeat("a", 60)+`","kind":"positive"}`)
	mustCreateType(t, env.api, "1", `{"name":"`+strings.Repeat("é", 60)+`","kind":"negative"}`)
	mustCreateType(t, env.api, "1", `{"name":"x","kind":"positive"}`)
	for _, icon := range icons {
		mustCreateType(t, env.api, "1", `{"name":"icon `+icon+`","kind":"positive","icon":"`+icon+`"}`)
	}

	// Rejected requests store nothing (beyond the seeded defaults).
	if got := len(env.store.types); got != len(DefaultTypes)+3+len(icons) {
		t.Errorf("stored types = %d", got)
	}
}

func TestDuplicateNamesAreCaseInsensitiveAndPerUser(t *testing.T) {
	env := newEnv(&fakeHealth{})
	for _, name := range []string{"meditation", "MEDITATION", " Meditation "} {
		rec := do(t, env.api, "1", http.MethodPost, typesPath, `{"name":"`+name+`","kind":"positive"}`)
		if rec.Code != http.StatusConflict {
			t.Fatalf("%q = %d", name, rec.Code)
		}
		body := decode[errorBody](t, rec)
		if body.Error == "" || body.Fields["name"] != "already exists" {
			t.Fatalf("body = %+v", body)
		}
	}
	// Another user may use the same name.
	mustCreateType(t, env.api, "2", `{"name":"Yoga","kind":"positive"}`)
	mustCreateType(t, env.api, "1", `{"name":"Yoga","kind":"positive"}`)
}

func TestTypeCapIs50(t *testing.T) {
	env := newEnv(&fakeHealth{})
	listTypes(t, env.api, "1") // seeds the 5 defaults, which count
	for i := len(DefaultTypes); i < maxTypes; i++ {
		mustCreateType(t, env.api, "1", fmt.Sprintf(`{"name":"T%d","kind":"positive"}`, i))
	}
	rec := do(t, env.api, "1", http.MethodPost, typesPath, `{"name":"One too many","kind":"positive"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
	}
	if got := decode[errorBody](t, rec).Error; got != "at most 50 types per user" {
		t.Errorf("error = %q", got)
	}
	// Another user is unaffected; deleting frees a slot.
	mustCreateType(t, env.api, "2", `{"name":"Fine","kind":"positive"}`)
	last := typeNamed(t, env.api, "1", "T49")
	do(t, env.api, "1", http.MethodDelete, typesPath+"/"+strconv.FormatInt(last.ID, 10), "")
	mustCreateType(t, env.api, "1", `{"name":"Now fits","kind":"positive"}`)
}

func put(t *testing.T, api http.Handler, user string, id int64, body string) *errorOrType {
	t.Helper()
	rec := do(t, api, user, http.MethodPut, typesPath+"/"+strconv.FormatInt(id, 10), body)
	return &errorOrType{code: rec.Code, Type: decodeLoose[Type](t, rec), Err: decodeLoose[errorBody](t, rec)}
}

type errorOrType struct {
	code int
	Type Type
	Err  errorBody
}

func TestReplaceTypeRenameAndIcon(t *testing.T) {
	env := newEnv(&fakeHealth{})
	ty := typeNamed(t, env.api, "1", "Meditation")
	mustLog(t, env.api, "1", ty.ID, "2026-03-10") // sessions do not block renames

	got := put(t, env.api, "1", ty.ID, `{"name":"Mindful sitting","kind":"positive","icon":"leaf"}`)
	if got.code != http.StatusOK || got.Type.Name != "Mindful sitting" || got.Type.Icon != "leaf" ||
		got.Type.SessionCount != 1 || got.Type.ID != ty.ID || !got.Type.CreatedAt.Equal(ty.CreatedAt) {
		t.Fatalf("got %+v", got)
	}
	// Renaming to its own name in another case is not a duplicate.
	if got := put(t, env.api, "1", ty.ID, `{"name":"MINDFUL SITTING","kind":"positive"}`); got.code != http.StatusOK || got.Type.Icon != "heart" {
		t.Fatalf("got %+v", got)
	}
	// Renaming onto another type's name is.
	if got := put(t, env.api, "1", ty.ID, `{"name":"phone downtime","kind":"positive"}`); got.code != http.StatusConflict || got.Err.Fields["name"] == "" {
		t.Fatalf("got %+v", got)
	}
	if got := put(t, env.api, "1", ty.ID, `{"name":"","kind":"positive"}`); got.code != http.StatusBadRequest {
		t.Fatalf("got %+v", got)
	}
}

func TestReplaceTypeKindChangeWithoutSessions(t *testing.T) {
	env := newEnv(&fakeHealth{})
	ty := typeNamed(t, env.api, "1", "Meditation")
	got := put(t, env.api, "1", ty.ID, `{"name":"Meditation","kind":"negative","icon":"lotus"}`)
	if got.code != http.StatusOK || got.Type.Kind != KindNegative {
		t.Fatalf("got %+v", got)
	}
}

func TestReplaceTypeKindChangeWithSessionsConflicts(t *testing.T) {
	env := newEnv(&fakeHealth{})
	ty := typeNamed(t, env.api, "1", "Meditation")
	mustLog(t, env.api, "1", ty.ID, "2026-03-10")
	mustLog(t, env.api, "1", ty.ID, "2026-03-11")

	got := put(t, env.api, "1", ty.ID, `{"name":"Meditation","kind":"negative","icon":"lotus"}`)
	if got.code != http.StatusConflict {
		t.Fatalf("code = %d", got.code)
	}
	const msg = "cannot change the kind of a type that has sessions"
	if got.Err.Error != msg || got.Err.Fields["kind"] == "" || got.Err.SessionCount == nil || *got.Err.SessionCount != 2 {
		t.Fatalf("body = %+v", got.Err)
	}
	if again := typeNamed(t, env.api, "1", "Meditation"); again.Kind != KindPositive {
		t.Fatalf("kind changed to %q despite the 409", again.Kind)
	}
	// Sending the same kind is not a change.
	if got := put(t, env.api, "1", ty.ID, `{"name":"Meditation","kind":"positive","icon":"sun"}`); got.code != http.StatusOK {
		t.Fatalf("code = %d", got.code)
	}
}

func TestDeleteTypeUnusedAndUsed(t *testing.T) {
	env := newEnv(&fakeHealth{})
	used := typeNamed(t, env.api, "1", "Meditation")
	unused := typeNamed(t, env.api, "1", "Socializing")
	mustLog(t, env.api, "1", used.ID, "2026-03-10")
	mustLog(t, env.api, "1", used.ID, "2026-03-10")
	mustLog(t, env.api, "1", used.ID, "2026-03-11")

	rec := do(t, env.api, "1", http.MethodDelete, typesPath+"/"+strconv.FormatInt(used.ID, 10), "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("code = %d", rec.Code)
	}
	body := decode[errorBody](t, rec)
	if body.Error != "cannot delete a type that has sessions" || body.SessionCount == nil || *body.SessionCount != 3 {
		t.Fatalf("body = %+v", body)
	}

	rec = do(t, env.api, "1", http.MethodDelete, typesPath+"/"+strconv.FormatInt(unused.ID, 10), "")
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("code = %d body %q", rec.Code, rec.Body)
	}
	if rec := do(t, env.api, "1", http.MethodDelete, typesPath+"/"+strconv.FormatInt(unused.ID, 10), ""); rec.Code != http.StatusNotFound {
		t.Fatalf("second delete = %d", rec.Code)
	}
}

func TestSessionCountInList(t *testing.T) {
	env := newEnv(&fakeHealth{})
	a := typeNamed(t, env.api, "1", "Meditation")
	mustLog(t, env.api, "1", a.ID, "2026-03-10")
	mustLog(t, env.api, "1", a.ID, "2026-04-10") // any month counts
	if got := typeNamed(t, env.api, "1", "Meditation").SessionCount; got != 2 {
		t.Fatalf("session_count = %d", got)
	}
	if got := typeNamed(t, env.api, "1", "Fit of anger").SessionCount; got != 0 {
		t.Fatalf("session_count = %d", got)
	}
}

func TestTypeOwnershipIsolation(t *testing.T) {
	env := newEnv(&fakeHealth{})
	mine := typeNamed(t, env.api, "1", "Meditation")
	listTypes(t, env.api, "2")
	path := typesPath + "/" + strconv.FormatInt(mine.ID, 10)

	for _, tc := range []struct{ method, body string }{
		{http.MethodPut, `{"name":"Hijack","kind":"positive"}`},
		{http.MethodDelete, ``},
	} {
		if rec := do(t, env.api, "2", tc.method, path, tc.body); rec.Code != http.StatusNotFound {
			t.Errorf("%s another user's type = %d, want 404", tc.method, rec.Code)
		}
	}
	if got := typeNamed(t, env.api, "1", "Meditation"); got.Name != "Meditation" {
		t.Fatal("type was modified by another user")
	}
	for _, ty := range listTypes(t, env.api, "2") {
		if ty.ID == mine.ID {
			t.Fatal("user 2 sees user 1's type")
		}
	}
}

func TestMalformedTypeIDIsNotFound(t *testing.T) {
	env := newEnv(&fakeHealth{})
	for _, id := range []string{"abc", "0", "-1", "1.5", "99999999999999999999", "999"} {
		for _, method := range []string{http.MethodPut, http.MethodDelete} {
			rec := do(t, env.api, "1", method, typesPath+"/"+id, `{"name":"X","kind":"positive"}`)
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s = %d, want 404", method, id, rec.Code)
			}
		}
	}
}
