package offer

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"golang.org/x/crypto/argon2"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Server struct {
	DB          *DB
	AI          *AI
	authSlots   chan struct{}
	importSlots chan struct{}
}

func NewServer(d *DB, a *AI) *Server {
	return &Server{DB: d, AI: a, authSlots: make(chan struct{}, 4), importSlots: make(chan struct{}, 2)}
}
func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, e error) {
	code := 500
	msg := "Не удалось выполнить запрос"
	var he *HTTPError
	if errors.As(e, &he) {
		code = he.Code
		msg = he.Message
	} else if errors.Is(e, ErrConflict) {
		code = 409
		msg = e.Error()
	}
	send(w, code, map[string]any{"error": msg})
}
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1024*1024)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if e := dec.Decode(v); e != nil {
		return apiError(400, "Некорректные данные запроса")
	}
	if e := dec.Decode(&struct{}{}); e != io.EOF {
		return apiError(400, "Ожидается один JSON-объект")
	}
	return nil
}
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if e := s.DB.Pool.Ping(r.Context()); e != nil {
			fail(w, e)
			return
		}
		send(w, 200, map[string]any{"status": "ok", "aiConfigured": s.AI.Key != "", "model": s.AI.Model})
	})
	m.HandleFunc("GET /v1/catalog", func(w http.ResponseWriter, r *http.Request) { send(w, 200, LoadCatalog()) })
	m.HandleFunc("POST /v1/auth/{action}", s.auth)
	m.HandleFunc("GET /v1/state", s.protected(func(w http.ResponseWriter, r *http.Request, uid string) {
		st, e := s.DB.State(r.Context(), uid)
		if e != nil {
			fail(w, e)
			return
		}
		send(w, 200, st)
	}))
	m.HandleFunc("POST /v1/commands/{kind}", s.protected(s.command))
	m.HandleFunc("POST /v1/ai/{kind}", s.protected(s.generate))
	m.HandleFunc("POST /v1/resumes/import", s.protected(s.importResume))
	m.HandleFunc("GET /v1/usage", s.protected(s.usage))
	m.HandleFunc("DELETE /v1/session", s.protected(func(w http.ResponseWriter, r *http.Request, uid string) {
		_, e := s.DB.Pool.Exec(r.Context(), "DELETE FROM sessions WHERE token_hash=$1", hash(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")))
		if e != nil {
			fail(w, e)
			return
		}
		send(w, 200, map[string]bool{"ok": true})
	}))
	m.HandleFunc("DELETE /v1/account", s.protected(func(w http.ResponseWriter, r *http.Request, uid string) {
		tx, e := s.DB.Pool.Begin(r.Context())
		if e != nil {
			fail(w, e)
			return
		}
		defer tx.Rollback(r.Context())
		_, e = tx.Exec(r.Context(), "UPDATE ai_requests SET result=NULL,request_hash='',kind='' WHERE user_id=$1", uid)
		if e == nil {
			_, e = tx.Exec(r.Context(), "DELETE FROM users WHERE id=$1", uid)
		}
		if e == nil {
			e = tx.Commit(r.Context())
		}
		if e != nil {
			fail(w, e)
			return
		}
		send(w, 200, map[string]bool{"ok": true})
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		m.ServeHTTP(w, r)
	})
}
func (s *Server) protected(fn func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		var uid string
		if len(token) < 32 || s.DB.Pool.QueryRow(r.Context(), "SELECT user_id FROM sessions WHERE token_hash=$1 AND expires_at>now()", hash(token)).Scan(&uid) != nil {
			fail(w, apiError(401, "Войдите в аккаунт"))
			return
		}
		fn(w, r, uid)
	}
}
func passwordHash(p string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	key := argon2.IDKey([]byte(p), salt, 3, 64*1024, 2, 32)
	return base64.RawStdEncoding.EncodeToString(salt) + "." + base64.RawStdEncoding.EncodeToString(key)
}
func verifyPassword(stored, p string) bool {
	parts := strings.Split(stored, ".")
	if len(parts) != 2 {
		return false
	}
	salt, e := base64.RawStdEncoding.DecodeString(parts[0])
	if e != nil {
		return false
	}
	key, e := base64.RawStdEncoding.DecodeString(parts[1])
	if e != nil {
		return false
	}
	return subtle.ConstantTimeCompare(key, argon2.IDKey([]byte(p), salt, 3, 64*1024, 2, 32)) == 1
}

var loginRE = regexp.MustCompile(`^[a-z0-9_]{3,32}$`)

func (s *Server) auth(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !s.DB.AuthLimit(r.Context(), "auth-ip:"+ip, 30) {
		fail(w, apiError(429, "Слишком много попыток. Повторите через 15 минут."))
		return
	}
	select {
	case s.authSlots <- struct{}{}:
		defer func() { <-s.authSlots }()
	default:
		fail(w, apiError(429, "Сервис занят, повторите позже"))
		return
	}
	var in struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if e := decode(w, r, &in); e != nil {
		fail(w, e)
		return
	}
	in.Login = strings.ToLower(strings.TrimSpace(in.Login))
	if !loginRE.MatchString(in.Login) || utf8.RuneCountInString(in.Password) < 10 || utf8.RuneCountInString(in.Password) > 128 || len(in.Password) > 512 {
		fail(w, apiError(400, "Логин: 3–32 латинских буквы, цифры или _. Пароль: 10–128 символов."))
		return
	}
	if !s.DB.AuthLimit(r.Context(), "auth-login:"+in.Login, 15) {
		fail(w, apiError(429, "Слишком много попыток входа"))
		return
	}
	uid := ""
	switch r.PathValue("action") {
	case "register":
		if !s.DB.AuthLimit(r.Context(), "register:"+ip, 5) {
			fail(w, apiError(429, "Лимит регистрации. Повторите позже."))
			return
		}
		uid = ID()
		_, e := s.DB.Pool.Exec(r.Context(), "INSERT INTO users(id,login,password,state) VALUES($1,$2,$3,$4)", uid, in.Login, passwordHash(in.Password), bytesOf(EmptyState()))
		if e != nil {
			fail(w, apiError(409, "Не удалось зарегистрировать этот логин"))
			return
		}
	case "login":
		var stored string
		e := s.DB.Pool.QueryRow(r.Context(), "SELECT id,password FROM users WHERE login=$1", in.Login).Scan(&uid, &stored)
		if e != nil {
			passwordHash(in.Password)
			fail(w, apiError(401, "Неверный логин или пароль"))
			return
		}
		if !verifyPassword(stored, in.Password) {
			fail(w, apiError(401, "Неверный логин или пароль"))
			return
		}
	default:
		fail(w, apiError(404, "Действие не найдено"))
		return
	}
	token := ID()
	_, e := s.DB.Pool.Exec(r.Context(), "INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '30 days')", hash(token), uid)
	if e != nil {
		fail(w, e)
		return
	}
	send(w, 200, map[string]string{"token": token, "userId": uid, "login": in.Login})
}

type Command struct {
	Revision    int          `json:"revision"`
	Profile     *Profile     `json:"profile,omitempty"`
	Resume      *Resume      `json:"resume,omitempty"`
	Job         *Job         `json:"job,omitempty"`
	Application *Application `json:"application,omitempty"`
	Step        string       `json:"step,omitempty"`
	Legacy      *State       `json:"legacy,omitempty"`
}

func (s *Server) command(w http.ResponseWriter, r *http.Request, uid string) {
	var in Command
	if e := decode(w, r, &in); e != nil {
		fail(w, e)
		return
	}
	st, e := s.DB.Change(r.Context(), uid, in.Revision, func(st *State) error {
		switch r.PathValue("kind") {
		case "profile":
			if in.Profile == nil {
				return apiError(400, "Нет профиля")
			}
			if len(bytesOf(in.Profile)) > 40000 {
				return apiError(400, "Профиль слишком большой")
			}
			st.Profile = *in.Profile
		case "resume":
			if in.Resume == nil || strings.TrimSpace(in.Resume.Title) == "" {
				return apiError(400, "Назовите резюме")
			}
			v := *in.Resume
			if len(bytesOf(v)) > 100000 {
				return apiError(400, "Резюме слишком большое")
			}
			latest := 0
			for _, old := range st.Resumes {
				if old.ID == v.ID && old.Version > latest {
					latest = old.Version
				}
			}
			if v.Version != latest {
				return ErrConflict
			}
			if latest == 0 {
				v.ID = ID()
			}
			v.Version = latest + 1
			st.Resumes = append(st.Resumes, v)
		case "job":
			if in.Job == nil || strings.TrimSpace(in.Job.Title) == "" || strings.TrimSpace(in.Job.Description) == "" {
				return apiError(400, "Добавьте название и описание вакансии")
			}
			j := *in.Job
			if len(bytesOf(j)) > 60000 {
				return apiError(400, "Вакансия слишком большая")
			}
			if j.URL != "" && !strings.HasPrefix(j.URL, "https://") && !strings.HasPrefix(j.URL, "http://") {
				return apiError(400, "Проверьте ссылку")
			}
			j.Educational = false
			j.ID = ID()
			st.Jobs = append(st.Jobs, j)
		case "application":
			if in.Application == nil {
				return apiError(400, "Нет отклика")
			}
			a := *in.Application
			if _, e := findJob(*st, a.JobID); e != nil {
				return e
			}
			if _, e := findResume(*st, a.ResumeID, a.ResumeVersion); e != nil {
				return e
			}
			if !strings.Contains("|Сохранено|Отклик|Собеседование|Тестовое|Предложение|Отказ|", "|"+a.Stage+"|") {
				return apiError(400, "Неизвестный этап")
			}
			found := false
			for i, old := range st.Applications {
				if old.ID == a.ID {
					st.Applications[i] = a
					found = true
				}
			}
			if !found {
				a.ID = ID()
				st.Applications = append(st.Applications, a)
			}
		case "step":
			if in.Step == "" {
				return apiError(400, "Нет шага")
			}
			found := false
			for i, x := range st.CompletedSteps {
				if x == in.Step {
					st.CompletedSteps = append(st.CompletedSteps[:i], st.CompletedSteps[i+1:]...)
					found = true
					break
				}
			}
			if !found {
				st.CompletedSteps = append(st.CompletedSteps, in.Step)
			}
		case "legacy":
			if st.LegacyImported || in.Legacy == nil {
				return apiError(409, "Перенос уже выполнен или данные отсутствуют")
			}
			st.LegacyImported = true
			if st.Profile == (Profile{}) {
				st.Profile = in.Legacy.Profile
			}
			for _, v := range in.Legacy.Resumes {
				v.ID = ID()
				v.Version = 1
				st.Resumes = append(st.Resumes, v)
			}
			for _, j := range in.Legacy.Jobs {
				if !j.Educational {
					j.ID = ID()
					st.Jobs = append(st.Jobs, j)
				}
			}
		default:
			return apiError(404, "Действие не найдено")
		}
		if len(bytesOf(st)) > 4*1024*1024 {
			return apiError(413, "Слишком много сохранённых данных")
		}
		return nil
	})
	if e != nil {
		fail(w, e)
		return
	}
	send(w, 200, st)
}
func (s *Server) usage(w http.ResponseWriter, r *http.Request, uid string) {
	var total, user float64
	var daily int
	e := s.DB.Pool.QueryRow(r.Context(), `SELECT coalesce(sum(cost),0),coalesce(sum(cost) FILTER(WHERE user_id=$1),0),count(*) FILTER(WHERE user_id=$1 AND created_at>=date_trunc('day',now())) FROM ai_requests WHERE created_at>=date_trunc('month',now())`, uid).Scan(&total, &user, &daily)
	if e != nil {
		fail(w, e)
		return
	}
	send(w, 200, map[string]any{"globalSpent": total, "userSpent": user, "dailyRequests": daily, "globalLimit": s.AI.GlobalLimit, "userLimit": s.AI.UserLimit, "dailyLimit": s.AI.DailyLimit, "configured": s.AI.Key != ""})
}

// Recover interrupted requests conservatively: keep the reserved charge and never re-send them.
func (s *Server) Recover(ctx context.Context) error {
	_, e := s.DB.Pool.Exec(ctx, "UPDATE ai_requests SET status='failed',finished_at=now() WHERE status='pending' AND created_at<now()-interval '3 minutes'")
	return e
}

// Only an explicitly trusted reverse proxy may supply the client IP.
func clientIP(r *http.Request) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	for _, value := range strings.Split(os.Getenv("TRUSTED_PROXY_CIDRS"), ",") {
		_, network, e := net.ParseCIDR(strings.TrimSpace(value))
		if e == nil && network.Contains(ip) {
			if forwarded := net.ParseIP(r.Header.Get("X-Real-IP")); forwarded != nil {
				return forwarded.String()
			}
		}
	}
	return host
}
