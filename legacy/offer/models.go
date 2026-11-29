package offer

import "encoding/json"

type Profile struct {
	Name       string `json:"name"`
	Direction  string `json:"direction"`
	Skills     string `json:"skills"`
	Experience string `json:"experience"`
	Interests  string `json:"interests"`
	City       string `json:"city"`
	Schedule   string `json:"schedule"`
	Salary     string `json:"salary"`
	Learning   string `json:"learning"`
}
type Resume struct {
	ID         string `json:"id"`
	Version    int    `json:"version"`
	Title      string `json:"title"`
	Name       string `json:"name"`
	Direction  string `json:"direction"`
	Summary    string `json:"summary"`
	Skills     string `json:"skills"`
	Experience string `json:"experience"`
	Education  string `json:"education"`
	Contacts   string `json:"contacts"`
	Confirmed  bool   `json:"confirmed"`
}
type Job struct {
	ID           string   `json:"id"`
	Direction    string   `json:"direction"`
	Title        string   `json:"title"`
	Company      string   `json:"company"`
	Description  string   `json:"description"`
	Requirements []string `json:"requirements"`
	Experience   string   `json:"experience"`
	Format       string   `json:"format"`
	Salary       string   `json:"salary"`
	URL          string   `json:"url"`
	Educational  bool     `json:"educational"`
}
type Direction struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}
type Catalog struct {
	Directions []Direction `json:"directions"`
	Jobs       []Job       `json:"jobs"`
	Resumes    []Resume    `json:"resumes"`
}
type Finding struct {
	Title   string   `json:"title"`
	Detail  string   `json:"detail"`
	Kind    string   `json:"kind"`
	Sources []string `json:"sources"`
}
type Recommendation struct {
	Direction string `json:"direction"`
	Reason    string `json:"reason"`
	Readiness string `json:"readiness"`
	Tasks     string `json:"tasks"`
	Gaps      string `json:"gaps"`
}
type Report struct {
	SourceTexts     map[string]string `json:"sourceTexts"`
	ID              string            `json:"id"`
	Kind            string            `json:"kind"`
	JobID           string            `json:"jobId"`
	ResumeID        string            `json:"resumeId"`
	ResumeVersion   int               `json:"resumeVersion"`
	Summary         string            `json:"summary"`
	Findings        []Finding         `json:"findings"`
	Steps           []string          `json:"steps"`
	Questions       []string          `json:"questions"`
	Recommendations []Recommendation  `json:"recommendations"`
	Message         string            `json:"message"`
	Outcome         string            `json:"outcome"`
}
type Message struct {
	Role string `json:"role"`
	Text string `json:"text"`
}
type Simulation struct {
	ID          string    `json:"id"`
	Job         Job       `json:"job"`
	Resume      Resume    `json:"resume"`
	CoverLetter string    `json:"coverLetter"`
	Messages    []Message `json:"messages"`
	Finished    bool      `json:"finished"`
	Report      *Report   `json:"report"`
	PreviousID  string    `json:"previousId"`
}
type Application struct {
	ID            string `json:"id"`
	JobID         string `json:"jobId"`
	ResumeID      string `json:"resumeId"`
	ResumeVersion int    `json:"resumeVersion"`
	Stage         string `json:"stage"`
	Letter        string `json:"letter"`
	Response      string `json:"response"`
	Note          string `json:"note"`
}
type State struct {
	Revision       int           `json:"revision"`
	Profile        Profile       `json:"profile"`
	Resumes        []Resume      `json:"resumes"`
	Jobs           []Job         `json:"jobs"`
	Reports        []Report      `json:"reports"`
	Simulations    []Simulation  `json:"simulations"`
	Applications   []Application `json:"applications"`
	CompletedSteps []string      `json:"completedSteps"`
	LegacyImported bool          `json:"legacyImported"`
}

func EmptyState() State {
	return State{Resumes: []Resume{}, Jobs: []Job{}, Reports: []Report{}, Simulations: []Simulation{}, Applications: []Application{}, CompletedSteps: []string{}}
}
func bytesOf(v any) []byte { b, _ := json.Marshal(v); return b }
