package initx

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jmoiron/sqlx"

	"offer-backend/config"
	"offer-backend/db/migrations"
	careerdomain "offer-backend/internal/career/core/domain"
	coachdomain "offer-backend/internal/coach/core/domain"
	shareddomain "offer-backend/internal/shared/core/domain"
	"offer-backend/pkg/postgres"
)

// Интеграционные тесты идут против настоящей PostgreSQL и HTTP-заглушки модели: деньги не тратятся.
// Запуск: OFFER_TEST_DATABASE_URL=postgres://.../offer_test?sslmode=disable go test ./internal/initx/
// Тесты очищают таблицы, поэтому работают только с базой, в имени которой есть /offer_test.

type fixture struct {
	t        *testing.T
	db       *sqlx.DB
	fake     *httptest.Server
	baseURL  string
	calls    atomic.Int32
	delay    atomic.Int64
	mu       sync.Mutex
	response func() careerdomain.Report
}

func setup(t *testing.T) *fixture {
	t.Helper()

	dsn := os.Getenv("OFFER_TEST_DATABASE_URL")
	if dsn == "" {
		// В CI база поднимается сервисом, и пропуск означал бы, что интеграционные тесты не идут.
		if os.Getenv("CI") != "" {
			t.Fatal("OFFER_TEST_DATABASE_URL is required in CI")
		}

		t.Skip("set OFFER_TEST_DATABASE_URL for PostgreSQL integration tests")
	}

	if !strings.Contains(dsn, "/offer_test") {
		t.Fatal("refusing non-test database")
	}

	ctx := context.Background()

	db, err := postgres.Open(ctx, postgres.Config{DSN: dsn, MaxConns: 16})
	if err != nil {
		t.Fatal(err)
	}

	if err = postgres.Migrate(ctx, db, migrations.Files); err != nil {
		t.Fatal(err)
	}

	const truncate = "truncate users, sessions, ai_requests, auth_attempts, vacancies cascade"
	if _, err = db.ExecContext(ctx, truncate); err != nil {
		t.Fatal(err)
	}

	f := &fixture{t: t, db: db}
	f.setResponse(func() careerdomain.Report {
		return careerdomain.Report{
			Summary: "Разбор",
			Findings: []careerdomain.Finding{{
				Title: "Опыт", Detail: "Уточнить", Kind: coachdomain.FindingUnknown, Sources: []string{"resume.experience"},
			}},
			Steps:   []string{"Добавить пример"},
			Message: "Расскажите о своём опыте",
		}
	})
	f.fake = httptest.NewServer(http.HandlerFunc(f.serveModel))
	t.Cleanup(func() {
		f.fake.Close()
		_ = db.Close()
	})

	f.baseURL = f.start(nil)

	return f
}

func (f *fixture) setResponse(fn func() careerdomain.Report) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.response = fn
}

// serveModel — заглушка OpenRouter: проверяет, что ценовые ограничения и схема переданы.
func (f *fixture) serveModel(w http.ResponseWriter, r *http.Request) {
	f.calls.Add(1)
	time.Sleep(time.Duration(f.delay.Load()))

	var payload map[string]any
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		f.t.Error(err)
	}

	if payload["provider"] == nil || payload["response_format"] == nil {
		f.t.Error("missing cost/schema controls")
	}

	f.mu.Lock()
	report := f.response()
	f.mu.Unlock()

	wire := map[string]any{}
	raw, _ := json.Marshal(report)
	_ = json.Unmarshal(raw, &wire)

	for _, k := range []string{"id", "kind", "jobId", "resumeId", "resumeVersion", "sourceTexts"} {
		delete(wire, k)
	}

	for _, k := range []string{"findings", "steps", "questions", "recommendations"} {
		if wire[k] == nil {
			wire[k] = []any{}
		}
	}

	content, _ := json.Marshal(wire)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"choices": []any{map[string]any{"message": map[string]string{"content": string(content)}, "finish_reason": "stop"}},
		"usage":   map[string]any{"cost": 0.0002},
	})
}

func testConfig(modelURL string) *config.Config {
	cfg := &config.Config{}
	cfg.Server.BodyLimitBytes = 6 << 20
	cfg.Server.ReadTimeout = 10 * time.Second
	cfg.Server.WriteTimeout = 30 * time.Second
	cfg.Server.IdleTimeout = 10 * time.Second
	cfg.Server.ShutdownTimeout = 5 * time.Second
	cfg.IAM.SessionTTL = time.Hour
	cfg.AI = config.AIConfig{
		APIKey: "test-key", Model: "test-model", BaseURL: modelURL, Timeout: 5 * time.Second,
		GlobalMonthUSD: 10, UserMonthUSD: 0.5, UserDailyRequests: 30,
	}
	cfg.Import = config.ImportConfig{
		MaxFileBytes: 5 << 20, MaxPages: 20, Timeout: 30 * time.Second, LibreOfficeBin: "libreoffice",
	}

	return cfg
}

// start поднимает ещё один экземпляр API на той же БД: так тесты меняют бюджет или прокси.
func (f *fixture) start(mutate func(*config.Config)) string {
	f.t.Helper()

	cfg := testConfig(f.fake.URL)
	if mutate != nil {
		mutate(cfg)
	}

	server := NewServer(cfg, f.db, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := server.MapHandlers(); err != nil {
		f.t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		f.t.Fatal(err)
	}

	go func() { _ = server.fiber.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true}) }()

	f.t.Cleanup(func() { _ = server.fiber.Shutdown() })

	return "http://" + ln.Addr().String()
}

type call struct {
	base, method, path, token, key string
	body                           any
	headers                        map[string]string
}

func (f *fixture) do(c call) (int, []byte) {
	f.t.Helper()

	if c.base == "" {
		c.base = f.baseURL
	}

	var body io.Reader = http.NoBody

	if c.body != nil {
		raw, _ := json.Marshal(c.body)
		body = bytes.NewReader(raw)
	}

	req, _ := http.NewRequestWithContext(context.Background(), c.method, c.base+c.path, body)
	req.Header.Set("Content-Type", "application/json")

	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	if c.key != "" {
		req.Header.Set("Idempotency-Key", c.key)
	}

	for k, v := range c.headers {
		req.Header.Set(k, v)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, _ := io.ReadAll(resp.Body)

	return resp.StatusCode, raw
}

func (f *fixture) register(login string) string {
	f.t.Helper()

	code, raw := f.do(call{method: http.MethodPost, path: "/v1/auth/register",
		body: map[string]string{"login": login, "password": "test-password-123"}})
	if code != http.StatusOK {
		f.t.Fatalf("register: %d %s", code, raw)
	}

	var out map[string]string
	_ = json.Unmarshal(raw, &out)

	return out["token"]
}

func (f *fixture) state(token string) careerdomain.State {
	f.t.Helper()

	code, raw := f.do(call{method: http.MethodGet, path: "/v1/state", token: token})
	if code != http.StatusOK {
		f.t.Fatalf("state: %d %s", code, raw)
	}

	var st careerdomain.State
	if err := json.Unmarshal(raw, &st); err != nil {
		f.t.Fatal(err)
	}

	return st
}

func (f *fixture) command(token, kind string, cmd careerdomain.Command) (int, []byte) {
	return f.do(call{method: http.MethodPost, path: "/v1/commands/" + kind, token: token, body: cmd})
}

func (f *fixture) seed(token string) careerdomain.State {
	f.t.Helper()

	code, raw := f.command(token, "resume", careerdomain.Command{Resume: &careerdomain.Resume{
		Title: "Первое резюме", Experience: "Помогал покупателям", Confirmed: true,
	}})
	if code != http.StatusOK {
		f.t.Fatalf("seed: %d %s", code, raw)
	}

	return f.state(token)
}

func (f *fixture) ai(base, kind, token, key string, in coachdomain.GenerateReq) (int, []byte) {
	return f.do(call{base: base, method: http.MethodPost, path: "/v1/ai/" + kind, token: token, key: key, body: in})
}

func compareReq(st careerdomain.State) coachdomain.GenerateReq {
	r := st.Resumes[len(st.Resumes)-1]

	return coachdomain.GenerateReq{Revision: st.Revision, JobID: "food-1", ResumeID: r.ID, ResumeVersion: r.Version}
}

func TestAuthIsolationRevocationAndVersions(t *testing.T) {
	f := setup(t)
	a := f.register("alice")
	b := f.register("bob")
	st := f.seed(a)

	if len(f.state(b).Resumes) != 0 {
		t.Fatal("data leaked between users")
	}

	r := st.Resumes[0]
	if code, _ := f.command(a, "resume", careerdomain.Command{Revision: 0, Resume: &r}); code != http.StatusConflict {
		t.Fatalf("stale revision accepted: %d", code)
	}

	r.Summary = "Новая версия"
	if code, _ := f.command(a, "resume", careerdomain.Command{Revision: st.Revision, Resume: &r}); code != http.StatusOK {
		t.Fatalf("new version: %d", code)
	}

	if len(f.state(a).Resumes) != 2 {
		t.Fatal("version history lost")
	}

	foreign := coachdomain.GenerateReq{JobID: "food-1", ResumeID: r.ID, ResumeVersion: 1}
	if code, _ := f.ai("", "compare", b, shareddomain.NewID(), foreign); code != http.StatusNotFound {
		t.Fatalf("foreign resume: %d", code)
	}

	f.do(call{method: http.MethodDelete, path: "/v1/session", token: a})

	if code, _ := f.do(call{method: http.MethodGet, path: "/v1/state", token: a}); code != http.StatusUnauthorized {
		t.Fatalf("revoked token accepted: %d", code)
	}
}

func TestIdempotencyAndBudget(t *testing.T) {
	f := setup(t)
	token := f.register("budget")
	in := compareReq(f.seed(token))
	key := shareddomain.NewID()

	if code, raw := f.ai("", "compare", token, key, in); code != http.StatusOK {
		t.Fatalf("ai: %d %s", code, raw)
	}

	if code, _ := f.ai("", "compare", token, key, in); code != http.StatusOK || f.calls.Load() != 1 {
		t.Fatalf("replay: code %d, provider calls %d", code, f.calls.Load())
	}

	changed := in
	changed.Text = "changed"

	if code, _ := f.ai("", "compare", token, key, changed); code != http.StatusConflict {
		t.Fatalf("key reused for another payload: %d", code)
	}

	poor := f.start(func(c *config.Config) { c.AI.GlobalMonthUSD = 0.00021 })
	in.Revision = f.state(token).Revision

	if code, _ := f.ai(poor, "compare", token, shareddomain.NewID(), in); code != http.StatusTooManyRequests ||
		f.calls.Load() != 1 {
		t.Fatalf("global budget: code %d, provider calls %d", code, f.calls.Load())
	}

	code, raw := f.do(call{method: http.MethodGet, path: "/v1/usage", token: token})
	if code != http.StatusOK || !strings.Contains(string(raw), `"dailyRequests":1`) {
		t.Fatalf("usage: %d %s", code, raw)
	}
}

func TestConcurrentReservation(t *testing.T) {
	f := setup(t)
	token := f.register("parallel")
	in := compareReq(f.seed(token))
	f.delay.Store(int64(100 * time.Millisecond))
	key := shareddomain.NewID()

	var (
		wg        sync.WaitGroup
		successes atomic.Int32
	)

	for range 5 {
		wg.Go(func() {
			code, _ := f.ai("", "compare", token, key, in)
			if code == http.StatusOK {
				successes.Add(1)
			} else if code != http.StatusConflict {
				t.Errorf("unexpected %d", code)
			}
		})
	}

	wg.Wait()

	if f.calls.Load() != 1 || successes.Load() < 1 {
		t.Fatalf("parallel idempotency: calls %d, successes %d", f.calls.Load(), successes.Load())
	}
}

func TestInterviewContinuationAndRetry(t *testing.T) {
	f := setup(t)
	token := f.register("interview")
	st := f.seed(token)
	r := st.Resumes[0]

	start := coachdomain.GenerateReq{Revision: st.Revision, JobID: "food-1", ResumeID: r.ID, ResumeVersion: 1}
	if code, raw := f.ai("", "start", token, shareddomain.NewID(), start); code != http.StatusOK {
		t.Fatalf("start: %d %s", code, raw)
	}

	for i := range coachdomain.MinInterviewAnswers {
		st = f.state(token)

		if i == coachdomain.MinInterviewAnswers-1 {
			f.setResponse(func() careerdomain.Report {
				return careerdomain.Report{
					Summary: "Уточнить опыт", Message: "Учебное приглашение", Outcome: coachdomain.OutcomeInvitation,
					Findings: []careerdomain.Finding{{
						Title: "Опыт", Detail: "Пример назван", Kind: coachdomain.FindingEvidence,
						Sources: []string{"resume.experience"},
					}},
					Steps: []string{"Подготовить пример"},
				}
			})
		}

		msg := coachdomain.GenerateReq{
			Revision: st.Revision, SessionID: st.Simulations[0].ID, Text: "Я помогал покупателям выбирать товар",
		}
		if code, raw := f.ai("", "message", token, shareddomain.NewID(), msg); code != http.StatusOK {
			t.Fatalf("message %d: %d %s", i, code, raw)
		}
	}

	st = f.state(token)
	if sim := st.Simulations[0]; !sim.Finished || len(sim.Messages) != 11 || sim.Report == nil {
		t.Fatalf("interview state: %+v", sim)
	}

	more := coachdomain.GenerateReq{Revision: st.Revision, SessionID: st.Simulations[0].ID, Text: "Ещё ответ"}
	if code, _ := f.ai("", "message", token, shareddomain.NewID(), more); code != http.StatusConflict {
		t.Fatalf("finished interview modified: %d", code)
	}
}

func TestProviderFailureReservedCost(t *testing.T) {
	f := setup(t)
	token := f.register("failure")
	in := compareReq(f.seed(token))
	f.setResponse(func() careerdomain.Report {
		return careerdomain.Report{Findings: []careerdomain.Finding{
			{Title: "T", Detail: "D", Kind: coachdomain.FindingGap, Sources: []string{"invented"}},
		}}
	})

	key := shareddomain.NewID()
	if code, _ := f.ai("", "compare", token, key, in); code != http.StatusBadGateway {
		t.Fatalf("invalid response: %d", code)
	}

	if code, _ := f.ai("", "compare", token, key, in); code != http.StatusServiceUnavailable || f.calls.Load() != 1 {
		t.Fatalf("failed request replayed: code %d, calls %d", code, f.calls.Load())
	}

	var cost float64
	if err := f.db.Get(&cost, "select cost from ai_requests limit 1"); err != nil || cost <= 0 {
		t.Fatalf("cost not kept: %v %v", cost, err)
	}

	// Когда запрос завершился неудачей, изменения состояния снова разрешены.
	step := careerdomain.Command{Revision: f.state(token).Revision, Step: "x"}
	if code, _ := f.command(token, "step", step); code != http.StatusOK {
		t.Fatalf("state locked after failure: %d", code)
	}
}

func TestDeleteAccountKeepsOnlyAnonymousCosts(t *testing.T) {
	f := setup(t)
	token := f.register("delete_me")
	f.ai("", "compare", token, shareddomain.NewID(), compareReq(f.seed(token)))

	if code, raw := f.do(call{method: http.MethodDelete, path: "/v1/account", token: token}); code != http.StatusOK {
		t.Fatalf("delete: %d %s", code, raw)
	}

	var personal, total int
	_ = f.db.Get(&personal, "select count(*) from ai_requests where user_id is not null or result is not null "+
		"or request_hash <> ''")
	_ = f.db.Get(&total, "select count(*) from ai_requests")

	if personal != 0 || total != 1 {
		t.Fatalf("ai_requests after delete: personal %d, total %d", personal, total)
	}

	if code, _ := f.do(call{method: http.MethodGet, path: "/v1/state", token: token}); code != http.StatusUnauthorized {
		t.Fatalf("deleted token accepted: %d", code)
	}
}

func TestBudgetsAcrossUsersAndDailyLimit(t *testing.T) {
	f := setup(t)
	tokens := map[string]string{"one": f.register("one"), "two": f.register("two")}
	states := map[string]careerdomain.State{"one": f.seed(tokens["one"]), "two": f.seed(tokens["two"])}
	f.delay.Store(int64(150 * time.Millisecond))
	shared := f.start(func(c *config.Config) { c.AI.GlobalMonthUSD = 0.004 })

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		ok, lim int
	)

	for login := range tokens {
		wg.Go(func() {
			code, _ := f.ai(shared, "compare", tokens[login], shareddomain.NewID(), compareReq(states[login]))

			mu.Lock()
			defer mu.Unlock()

			switch code {
			case http.StatusOK:
				ok++
			case http.StatusTooManyRequests:
				lim++
			}
		})
	}

	wg.Wait()

	if ok != 1 || lim != 1 || f.calls.Load() != 1 {
		t.Fatalf("shared budget: ok %d, limited %d, calls %d", ok, lim, f.calls.Load())
	}

	var login string
	if err := f.db.Get(&login, "select u.login from ai_requests r join users u on u.id = r.user_id limit 1"); err != nil {
		t.Fatal(err)
	}

	daily := f.start(func(c *config.Config) { c.AI.UserDailyRequests = 1 })
	in := compareReq(f.state(tokens[login]))

	if code, _ := f.ai(daily, "compare", tokens[login], shareddomain.NewID(), in); code != http.StatusTooManyRequests {
		t.Fatalf("daily quota: %d", code)
	}
}

func TestThreeCareerJourneys(t *testing.T) {
	f := setup(t)
	token := f.register("journeys")

	for _, sc := range []struct{ name, skills, direction, job string }{
		{"Новичок", "Помогал гостям выбирать блюда", "", "food-1"},
		{"Смена профессии", "Работал с покупателями и кассой", "support", "support-1"},
		{"Разбор отказов", "Git, SQL, учебное приложение", "development", "development-2"},
	} {
		profile := &careerdomain.Profile{Skills: sc.skills, Direction: sc.direction}
		if code, raw := f.command(token, "profile", careerdomain.Command{
			Revision: f.state(token).Revision, Profile: profile,
		}); code != http.StatusOK {
			t.Fatalf("%s profile: %s", sc.name, raw)
		}

		resume := &careerdomain.Resume{Title: sc.name, Skills: sc.skills, Confirmed: true}
		if code, raw := f.command(token, "resume", careerdomain.Command{
			Revision: f.state(token).Revision, Resume: resume,
		}); code != http.StatusOK {
			t.Fatalf("%s resume: %s", sc.name, raw)
		}

		st := f.state(token)
		in := compareReq(st)
		in.JobID = sc.job

		if code, raw := f.ai("", "rejection", token, shareddomain.NewID(), in); code != http.StatusOK {
			t.Fatalf("journey %s: %d %s", sc.name, code, raw)
		}

		if f.state(token).Profile.Direction != sc.direction {
			t.Fatal("direction lost")
		}
	}
}

func TestApplicationsReferenceCatalogAndResumeVersions(t *testing.T) {
	f := setup(t)
	token := f.register("applicant")
	st := f.seed(token)
	r := st.Resumes[0]

	app := careerdomain.Application{JobID: "food-1", ResumeID: r.ID, ResumeVersion: 1, Stage: "Отклик"}
	if code, raw := f.command(token, "application", careerdomain.Command{
		Revision: st.Revision, Application: &app,
	}); code != http.StatusOK {
		t.Fatalf("application: %d %s", code, raw)
	}

	st = f.state(token)
	bad := app
	bad.Stage = "Неизвестно"

	if code, _ := f.command(token, "application", careerdomain.Command{
		Revision: st.Revision, Application: &bad,
	}); code != http.StatusBadRequest {
		t.Fatalf("unknown stage: %d", code)
	}

	missing := app
	missing.ResumeVersion = 9

	if code, _ := f.command(token, "application", careerdomain.Command{
		Revision: st.Revision, Application: &missing,
	}); code != http.StatusNotFound {
		t.Fatalf("missing resume version: %d", code)
	}

	if code, _ := f.command(token, "unknown", careerdomain.Command{Revision: st.Revision}); code != http.StatusNotFound {
		t.Fatalf("unknown command: %d", code)
	}
}

func TestResumeImportTXT(t *testing.T) {
	f := setup(t)
	token := f.register("importer")

	var body bytes.Buffer

	w := multipart.NewWriter(&body)
	part, _ := w.CreateFormFile("file", "Моё резюме.txt")
	_, _ = part.Write([]byte("О себе\nЛюблю помогать\nНавыки\nКасса"))
	_ = w.Close()

	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, f.baseURL+"/v1/resumes/import", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	var out struct {
		Resume            careerdomain.Resume `json:"resume"`
		NeedsConfirmation bool                `json:"needsConfirmation"`
	}

	_ = json.NewDecoder(resp.Body).Decode(&out)

	if resp.StatusCode != http.StatusOK || !out.NeedsConfirmation || out.Resume.Title != "Моё резюме" ||
		out.Resume.Skills != "Касса" || out.Resume.Summary != "Люблю помогать" {
		t.Fatalf("import: %d %+v", resp.StatusCode, out)
	}
}

// TestProxyHeaderRequiresTrust: X-Real-IP учитывается только от доверенного прокси.
// Проверяется через лимит регистраций с одного IP.
func TestProxyHeaderRequiresTrust(t *testing.T) {
	f := setup(t)
	trusted := f.start(func(c *config.Config) { c.Server.TrustedProxies = []string{"127.0.0.0/8"} })

	registerFrom := func(base, login, ip string) int {
		code, _ := f.do(call{base: base, method: http.MethodPost, path: "/v1/auth/register",
			headers: map[string]string{"X-Real-IP": ip},
			body:    map[string]string{"login": login, "password": "test-password-123"}})

		return code
	}

	// Через доверенный прокси разные X-Real-IP — разные клиенты, лимит 5 на IP не срабатывает.
	for i := range 6 {
		ip := "203.0.113." + string(rune('1'+i))
		if code := registerFrom(trusted, "trusted_"+string(rune('a'+i)), ip); code != http.StatusOK {
			t.Fatalf("trusted proxy registration %d: %d", i, code)
		}
	}

	// Без доверия заголовок игнорируется: все запросы с 127.0.0.1, шестая регистрация упирается в лимит.
	codes := make([]int, 0, 6)
	for i := range 6 {
		codes = append(codes, registerFrom(f.baseURL, "spoof_"+string(rune('a'+i)), "198.51.100."+string(rune('1'+i))))
	}

	if codes[4] != http.StatusOK || codes[5] != http.StatusTooManyRequests {
		t.Fatalf("spoofed X-Real-IP bypassed the limit: %v", codes)
	}
}
