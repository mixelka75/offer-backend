package offer

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCatalogCoversCareers(t *testing.T) {
	c := LoadCatalog()
	if len(c.Directions) != 12 || len(c.Jobs) != 36 || len(c.Resumes) != 24 {
		t.Fatal("catalog sizes")
	}
	ids := map[string]bool{}
	for _, d := range c.Directions {
		n, r := 0, 0
		for _, j := range c.Jobs {
			if ids[j.ID] && j.Direction == d.ID {
				t.Fatal("duplicate job")
			}
			if j.Direction == d.ID {
				n++
				ids[j.ID] = true
				if !j.Educational || len(j.Requirements) < 2 {
					t.Fatal("invalid teaching job")
				}
			}
		}
		for _, v := range c.Resumes {
			if v.Direction == d.ID {
				r++
			}
		}
		if n != 3 || r != 2 {
			t.Fatal(d.ID)
		}
	}
}
func TestPasswords(t *testing.T) {
	h := passwordHash("long-password-123")
	if !verifyPassword(h, "long-password-123") || verifyPassword(h, "other-password") || h == passwordHash("long-password-123") {
		t.Fatal("password hashing")
	}
}
func docx(text string, pages int) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	fct, _ := z.Create("[Content_Types].xml")
	fmt.Fprint(fct, `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`)
	frel, _ := z.Create("_rels/.rels")
	fmt.Fprint(frel, `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`)

	f, _ := z.Create("word/document.xml")
	fmt.Fprintf(f, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>%s</w:t></w:r></w:p></w:body></w:document>`, text)
	f, _ = z.Create("docProps/app.xml")
	fmt.Fprintf(f, "<Properties><Pages>%d</Pages></Properties>", pages)
	z.Close()
	return b.Bytes()
}
func TestImportLimitsAndCyrillic(t *testing.T) {
	for _, in := range []struct {
		name string
		b    []byte
		ok   bool
	}{{"r.txt", []byte("Мой опыт"), true}, {"r.docx", docx("Я помогал покупателям", 2), true}, {"r.docx", docx("Много страниц", 21), false}, {"r.txt", bytes.Repeat([]byte("a"), 5*1024*1024+1), false}, {"r.pdf", []byte("broken"), false}, {"r.txt", []byte{}, false}, {"r.exe", []byte("hello"), false}} {
		_, e := Extract(context.Background(), in.name, in.b)
		if (e == nil) != in.ok {
			t.Fatalf("%s: %v", in.name, e)
		}
	}
}
func TestPromptPrivacyAndOwnership(t *testing.T) {
	st := EmptyState()
	st.Profile.Name = "PRIVATE_NAME"
	st.Resumes = []Resume{{ID: "r", Version: 1, Confirmed: true, Contacts: "PRIVATE_PHONE", Experience: "Мой реальный опыт"}}
	src, _, e := buildPrompt("compare", st, AIInput{JobID: "food-1", ResumeID: "r", ResumeVersion: 1})
	if e != nil {
		t.Fatal(e)
	}
	b := string(bytesOf(src))
	if strings.Contains(b, "PRIVATE_") {
		t.Fatal("contacts leaked")
	}
	_, _, e = buildPrompt("message", st, AIInput{SessionID: "another-user"})
	if e == nil {
		t.Fatal("foreign session accepted")
	}
}
func TestReportSourcesAndPrematureEnd(t *testing.T) {
	e := validateReport("compare", Report{Findings: []Finding{{Sources: []string{"invented"}}}}, map[string]any{"resume.skills": "касса"})
	if e == nil {
		t.Fatal("invented source")
	}
	st := EmptyState()
	st.Simulations = []Simulation{{ID: "s", Messages: []Message{{"hr", "Вопрос"}}}}
	r := Report{Message: "Отказ", Outcome: "rejection"}
	if applyResult(&st, "message", AIInput{SessionID: "s", Text: "Мой ответ"}, &r) == nil {
		t.Fatal("premature end")
	}
}

type fixture struct {
	db       *DB
	s        *Server
	http     *httptest.Server
	fake     *httptest.Server
	calls    atomic.Int32
	response func() Report
	delay    time.Duration
}

func setup(t *testing.T) *fixture {
	t.Helper()
	url := os.Getenv("OFFER_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set OFFER_TEST_DATABASE_URL for PostgreSQL integration tests")
	}
	if !strings.Contains(url, "/offer_test") {
		t.Fatal("refusing non-test database")
	}
	d, e := Open(context.Background(), url)
	if e != nil {
		t.Fatal(e)
	}
	if e = d.Migrate(context.Background()); e != nil {
		t.Fatal(e)
	}
	_, e = d.Pool.Exec(context.Background(), "TRUNCATE users, sessions, ai_requests, auth_attempts CASCADE")
	if e != nil {
		t.Fatal(e)
	}
	f := &fixture{db: d}
	f.response = func() Report {
		return Report{Summary: "Разбор", Findings: []Finding{{Title: "Опыт", Detail: "Уточнить", Kind: "unknown", Sources: []string{"resume.experience"}}}, Steps: []string{"Добавить пример"}, Questions: []string{}, Recommendations: []Recommendation{}, Message: "Расскажите о своём опыте", Outcome: ""}
	}
	f.fake = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		time.Sleep(f.delay)
		var payload map[string]any
		if e := json.NewDecoder(r.Body).Decode(&payload); e != nil {
			t.Error(e)
		}
		if payload["provider"] == nil || payload["response_format"] == nil {
			t.Error("missing cost/schema controls")
		}
		result := f.response()
		wire := map[string]any{}
		json.Unmarshal(bytesOf(result), &wire)
		for _, k := range []string{"id", "kind", "jobId", "resumeId", "resumeVersion", "sourceTexts"} {
			delete(wire, k)
		}
		send(w, 200, map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": string(bytesOf(wire))}, "finish_reason": "stop"}}, "usage": map[string]any{"cost": 0.0002}})
	}))
	a := NewAI()
	a.Key = "test-key"
	a.URL = f.fake.URL
	f.s = NewServer(d, a)
	f.http = httptest.NewServer(f.s.Handler())
	t.Cleanup(func() { f.http.Close(); f.fake.Close(); d.Pool.Close() })
	return f
}
func (f *fixture) request(t *testing.T, method, path, token, key string, body any) (int, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, f.http.URL+path, bytes.NewReader(bytesOf(body)))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, e := http.DefaultClient.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}
func (f *fixture) register(t *testing.T, login string) string {
	code, b := f.request(t, "POST", "/v1/auth/register", "", "", map[string]string{"login": login, "password": "test-password-123"})
	if code != 200 {
		t.Fatalf("register: %d %s", code, b)
	}
	var a map[string]string
	json.Unmarshal(b, &a)
	return a["token"]
}
func (f *fixture) state(t *testing.T, token string) State {
	code, b := f.request(t, "GET", "/v1/state", token, "", nil)
	if code != 200 {
		t.Fatalf("state: %s", b)
	}
	var s State
	if e := json.Unmarshal(b, &s); e != nil {
		t.Fatal(e)
	}
	return s
}
func (f *fixture) seed(t *testing.T, token string) State {
	code, b := f.request(t, "POST", "/v1/commands/resume", token, "", Command{Revision: 0, Resume: &Resume{Title: "Первое резюме", Experience: "Помогал покупателям", Confirmed: true}})
	if code != 200 {
		t.Fatalf("seed: %d %s", code, b)
	}
	return f.state(t, token)
}
func TestAuthIsolationRevocationAndVersions(t *testing.T) {
	f := setup(t)
	a := f.register(t, "alice")
	b := f.register(t, "bob")
	st := f.seed(t, a)
	if len(f.state(t, b).Resumes) != 0 {
		t.Fatal("data leaked")
	}
	r := st.Resumes[0]
	code, _ := f.request(t, "POST", "/v1/commands/resume", a, "", Command{Revision: 0, Resume: &r})
	if code != 409 {
		t.Fatal("stale state accepted")
	}
	r.Summary = "Новая версия"
	code, _ = f.request(t, "POST", "/v1/commands/resume", a, "", Command{Revision: st.Revision, Resume: &r})
	if code != 200 || len(f.state(t, a).Resumes) != 2 {
		t.Fatal("version history")
	}
	foreign := AIInput{Revision: 0, JobID: "food-1", ResumeID: r.ID, ResumeVersion: 1}
	code, _ = f.request(t, "POST", "/v1/ai/compare", b, ID(), foreign)
	if code != 404 {
		t.Fatalf("foreign resume: %d", code)
	}
	f.request(t, "DELETE", "/v1/session", a, "", nil)
	code, _ = f.request(t, "GET", "/v1/state", a, "", nil)
	if code != 401 {
		t.Fatal("revoked token accepted")
	}
}
func TestIdempotencyAndBudget(t *testing.T) {
	f := setup(t)
	token := f.register(t, "budget")
	st := f.seed(t, token)
	in := AIInput{Revision: st.Revision, JobID: "food-1", ResumeID: st.Resumes[0].ID, ResumeVersion: 1}
	key := ID()
	code, b := f.request(t, "POST", "/v1/ai/compare", token, key, in)
	if code != 200 {
		t.Fatalf("ai: %d %s", code, b)
	}
	code, _ = f.request(t, "POST", "/v1/ai/compare", token, key, in)
	if code != 200 || f.calls.Load() != 1 {
		t.Fatal("duplicate provider call")
	}
	in.Text = "changed"
	code, _ = f.request(t, "POST", "/v1/ai/compare", token, key, in)
	if code != 409 {
		t.Fatal("changed idempotency payload")
	}
	f.s.AI.GlobalLimit = 0.00021
	in.Revision = f.state(t, token).Revision
	code, _ = f.request(t, "POST", "/v1/ai/compare", token, ID(), in)
	if code != 429 || f.calls.Load() != 1 {
		t.Fatal("global budget not enforced")
	}
}
func TestConcurrentReservation(t *testing.T) {
	f := setup(t)
	token := f.register(t, "parallel")
	st := f.seed(t, token)
	f.delay = 100 * time.Millisecond
	in := AIInput{Revision: st.Revision, JobID: "food-1", ResumeID: st.Resumes[0].ID, ResumeVersion: 1}
	key := ID()
	var wg sync.WaitGroup
	var successes atomic.Int32
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, _ := f.request(t, "POST", "/v1/ai/compare", token, key, in)
			if code == 200 {
				successes.Add(1)
			} else if code != 409 {
				t.Errorf("unexpected %d", code)
			}
		}()
	}
	wg.Wait()
	if f.calls.Load() != 1 || successes.Load() < 1 {
		t.Fatal("parallel idempotency failure")
	}
}
func TestInterviewContinuationAndRetry(t *testing.T) {
	f := setup(t)
	token := f.register(t, "interview")
	st := f.seed(t, token)
	r := st.Resumes[0]
	code, b := f.request(t, "POST", "/v1/ai/start", token, ID(), AIInput{Revision: st.Revision, JobID: "food-1", ResumeID: r.ID, ResumeVersion: 1})
	if code != 200 {
		t.Fatalf("start: %s", b)
	}
	for i := 0; i < 5; i++ {
		st = f.state(t, token)
		if i == 4 {
			f.response = func() Report {
				return Report{Summary: "Уточнить опыт", Message: "Учебное приглашение", Outcome: "invitation", Findings: []Finding{{Title: "Опыт", Detail: "Пример назван", Kind: "evidence", Sources: []string{"resume.experience"}}}, Steps: []string{"Подготовить пример"}, Questions: []string{}, Recommendations: []Recommendation{}}
			}
		}
		code, b = f.request(t, "POST", "/v1/ai/message", token, ID(), AIInput{Revision: st.Revision, SessionID: st.Simulations[0].ID, Text: "Я помогал покупателям выбирать товар"})
		if code != 200 {
			t.Fatalf("message: %s", b)
		}
	}
	st = f.state(t, token)
	if !st.Simulations[0].Finished || len(st.Simulations[0].Messages) != 11 {
		t.Fatal("interview state")
	}
	code, _ = f.request(t, "POST", "/v1/ai/message", token, ID(), AIInput{Revision: st.Revision, SessionID: st.Simulations[0].ID, Text: "Ещё ответ"})
	if code != 409 {
		t.Fatal("finished interview modified")
	}
}
func TestProviderFailureReservedCost(t *testing.T) {
	f := setup(t)
	token := f.register(t, "failure")
	st := f.seed(t, token)
	f.s.AI.URL = f.fake.URL + "/bad"
	f.response = func() Report { return Report{Findings: []Finding{{Sources: []string{"invented"}}}} }
	key := ID()
	in := AIInput{Revision: st.Revision, JobID: "food-1", ResumeID: st.Resumes[0].ID, ResumeVersion: 1}
	code, _ := f.request(t, "POST", "/v1/ai/compare", token, key, in)
	if code != 502 {
		t.Fatalf("invalid response: %d", code)
	}
	f.request(t, "POST", "/v1/ai/compare", token, key, in)
	if f.calls.Load() != 1 {
		t.Fatal("failed request replayed")
	}
	var cost float64
	f.db.Pool.QueryRow(context.Background(), "SELECT cost FROM ai_requests LIMIT 1").Scan(&cost)
	if cost <= 0 {
		t.Fatal("unknown cost not reserved")
	}
}
func TestDeleteAccountKeepsOnlyAnonymousCosts(t *testing.T) {
	f := setup(t)
	token := f.register(t, "delete_me")
	st := f.seed(t, token)
	f.request(t, "POST", "/v1/ai/compare", token, ID(), AIInput{Revision: st.Revision, JobID: "food-1", ResumeID: st.Resumes[0].ID, ResumeVersion: 1})
	code, b := f.request(t, "DELETE", "/v1/account", token, "", nil)
	if code != 200 {
		t.Fatalf("delete: %s", b)
	}
	var n int
	f.db.Pool.QueryRow(context.Background(), "SELECT count(*) FROM ai_requests WHERE user_id IS NOT NULL OR result IS NOT NULL OR request_hash<>''").Scan(&n)
	if n != 0 {
		t.Fatal("personal AI data retained")
	}
	code, _ = f.request(t, "GET", "/v1/state", token, "", nil)
	if code != 401 {
		t.Fatal("deleted token accepted")
	}
}

func TestBudgetsAcrossUsersAndDailyLimit(t *testing.T) {
	f := setup(t)
	a := f.register(t, "one")
	b := f.register(t, "two")
	sa := f.seed(t, a)
	sb := f.seed(t, b)
	f.delay = 150 * time.Millisecond
	f.s.AI.GlobalLimit = 0.004
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, item := range []struct {
		token string
		state State
	}{{a, sa}, {b, sb}} {
		wg.Add(1)
		go func(token string, st State) {
			defer wg.Done()
			code, _ := f.request(t, "POST", "/v1/ai/compare", token, ID(), AIInput{Revision: st.Revision, JobID: "food-1", ResumeID: st.Resumes[0].ID, ResumeVersion: 1})
			codes <- code
		}(item.token, item.state)
	}
	wg.Wait()
	close(codes)
	ok, limited := 0, 0
	for code := range codes {
		if code == 200 {
			ok++
		}
		if code == 429 {
			limited++
		}
	}
	if ok != 1 || limited != 1 || f.calls.Load() != 1 {
		t.Fatalf("shared budget ok=%d limited=%d calls=%d", ok, limited, f.calls.Load())
	}
	f.s.AI.GlobalLimit = 10
	f.s.AI.DailyLimit = 1
	var uid string
	f.db.Pool.QueryRow(context.Background(), "SELECT user_id FROM ai_requests LIMIT 1").Scan(&uid)
	var token string
	if err := f.db.Pool.QueryRow(context.Background(), "SELECT login FROM users WHERE id=$1", uid).Scan(&token); err != nil {
		t.Fatal(err)
	}
	if token == "one" {
		token = a
	} else {
		token = b
	}
	st := f.state(t, token)
	code, _ := f.request(t, "POST", "/v1/ai/compare", token, ID(), AIInput{Revision: st.Revision, JobID: "food-1", ResumeID: st.Resumes[0].ID, ResumeVersion: 1})
	if code != 429 {
		t.Fatal("daily quota")
	}
}
func TestThreeCareerJourneys(t *testing.T) {
	f := setup(t)
	token := f.register(t, "journeys")
	for _, scenario := range []struct{ name, skills, direction, job string }{{"Новичок", "Помогал гостям выбирать блюда", "", "food-1"}, {"Смена профессии", "Работал с покупателями и кассой", "support", "support-1"}, {"Разбор отказов", "Git, SQL, учебное приложение", "development", "development-2"}} {
		st := f.state(t, token)
		code, b := f.request(t, "POST", "/v1/commands/profile", token, "", Command{Revision: st.Revision, Profile: &Profile{Skills: scenario.skills, Direction: scenario.direction}})
		if code != 200 {
			t.Fatal(string(b))
		}
		st = f.state(t, token)
		code, b = f.request(t, "POST", "/v1/commands/resume", token, "", Command{Revision: st.Revision, Resume: &Resume{Title: scenario.name, Skills: scenario.skills, Confirmed: true}})
		if code != 200 {
			t.Fatal(string(b))
		}
		st = f.state(t, token)
		r := st.Resumes[len(st.Resumes)-1]
		code, b = f.request(t, "POST", "/v1/ai/rejection", token, ID(), AIInput{Revision: st.Revision, JobID: scenario.job, ResumeID: r.ID, ResumeVersion: 1})
		if code != 200 {
			t.Fatalf("journey %s: %s", scenario.name, b)
		}
		if f.state(t, token).Profile.Direction != scenario.direction {
			t.Fatal("direction lost")
		}
	}
}
func TestUnknownCostTimeoutAndPriceControls(t *testing.T) {
	a := NewAI()
	a.Key = "test"
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(50 * time.Millisecond)
		send(w, 500, map[string]string{"error": "no"})
	}))
	defer fake.Close()
	a.URL = fake.URL
	a.Client = &http.Client{Timeout: 10 * time.Millisecond}
	_, _, e := a.call(context.Background(), a.payload(map[string]any{}, "test", 2048))
	if e == nil {
		t.Fatal("timeout not reported")
	}
	var payload map[string]any
	json.Unmarshal(a.payload(map[string]any{}, "test", 2048), &payload)
	provider := payload["provider"].(map[string]any)
	price := provider["max_price"].(map[string]any)
	if price["prompt"].(float64) != 0.15 || price["completion"].(float64) != 0.40 || payload["max_tokens"].(float64) != 2048 {
		t.Fatal("price controls")
	}
}
func TestImportSectionRecognition(t *testing.T) {
	r := DraftFromText("Моё резюме", "О себе\nЛюблю помогать\nКлючевые навыки\nКасса\nОпыт работы\nМагазин\nОбразование\nКолледж\nКонтакты\nexample@example.test")
	if r.Confirmed || r.Summary != "Люблю помогать" || r.Skills != "Касса" || r.Experience != "Магазин" || r.Contacts != "example@example.test" {
		t.Fatalf("bad sections: %+v", r)
	}
}
func TestProxyHeaderRequiresTrust(t *testing.T) {
	req := httptest.NewRequest("POST", "/", nil)
	req.RemoteAddr = "10.1.1.2:1234"
	req.Header.Set("X-Real-IP", "203.0.113.10")
	t.Setenv("TRUSTED_PROXY_CIDRS", "")
	if clientIP(req) != "10.1.1.2" {
		t.Fatal("untrusted spoofed IP")
	}
	t.Setenv("TRUSTED_PROXY_CIDRS", "10.0.0.0/8")
	if clientIP(req) != "203.0.113.10" {
		t.Fatal("trusted proxy")
	}
}
