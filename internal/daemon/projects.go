package daemon

import (
	"encoding/json"
	"html/template"
	"net/http"
	"sync"
)

const maxRegisterBody = 64 << 10

var projectPage = template.Must(template.New("project").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>{{.Name}} - stile</title>
</head>
<body>
<h1>{{.Name}}</h1>
<p>{{.Path}}</p>
<p>project id: {{.ID}}</p>
</body>
</html>
`))

type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type registry struct {
	mu       sync.Mutex
	projects map[string]Project
}

func newRegistry() *registry {
	return &registry{projects: map[string]Project{}}
}

func (r *registry) add(project Project) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.projects[project.ID] = project
}

func (r *registry) get(id string) (Project, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	project, ok := r.projects[id]
	return project, ok
}

func (r *registry) handleRegister(w http.ResponseWriter, req *http.Request) {
	var project Project
	body := http.MaxBytesReader(w, req.Body, maxRegisterBody)
	if err := json.NewDecoder(body).Decode(&project); err != nil {
		http.Error(w, "invalid project: "+err.Error(), http.StatusBadRequest)
		return
	}
	if project.ID == "" || project.Name == "" {
		http.Error(w, "invalid project: id and name are required", http.StatusBadRequest)
		return
	}
	r.add(project)
	w.WriteHeader(http.StatusNoContent)
}

func (r *registry) handleProjectPage(w http.ResponseWriter, req *http.Request) {
	project, ok := r.get(req.PathValue("id"))
	if !ok {
		http.NotFound(w, req)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	projectPage.Execute(w, project)
}

func (r *registry) handleProjectJSON(w http.ResponseWriter, req *http.Request) {
	project, ok := r.get(req.PathValue("id"))
	if !ok {
		http.NotFound(w, req)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(project)
}
