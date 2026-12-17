package projects

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

type App struct {
	mux          *http.ServeMux
	storage      Storage
	idemStore    map[string]projectItem
	idemStoreMux sync.Mutex
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mux.ServeHTTP(w, r)
}

func NewServer() http.Handler {
	app := &App{
		mux:          http.NewServeMux(),
		storage:      NewStorage(),
		idemStore:    make(map[string]projectItem),
		idemStoreMux: sync.Mutex{},
	}

	app.mux.Handle("GET /v1/projects", http.HandlerFunc(app.GetProjects))
	app.mux.Handle("GET /v1/projects/{id}", http.HandlerFunc(app.GetProjects))
	app.mux.Handle("DELETE /v1/projects/{id}", http.HandlerFunc(app.DeleteProject))
	app.mux.Handle("POST /v1/projects", app.ContentTypeCheckMW(app.PostProjects))

	return app
}

func (a *App) ContentTypeCheckMW(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnsupportedMediaType)
			writeJson(w, map[string]string{"error": "Content-Type must be application/json"})
			return
		}
		next(w, r)
	})
}

func (a *App) DeleteProject(w http.ResponseWriter, r *http.Request) {
	pathId := r.PathValue("id")
	if !a.storage.Delete(pathId) {
		http.Error(w, "Project not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) GetProjects(w http.ResponseWriter, r *http.Request) {
	pathValue := r.PathValue("id")
	if pathValue != "" {
		p, ok := a.storage.GetById(pathValue)
		if !ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			writeJson(w, map[string]string{"error": "Project not found"})
			return
		}
		writeJson(w, p)
		return
	} else {
		query := r.URL.Query()
		limitString := query.Get("limit")
		limit := 20 //default, 100 max
		cursorString := query.Get("cursor")
		cursor := 0

		if limitString != "" {
			parsedLimit, err := strconv.Atoi(limitString)
			if err != nil {
				http.Error(w, "Invalid limit", http.StatusBadRequest)
				return
			}
			if err == nil && parsedLimit > 0 {
				if parsedLimit > 100 {
					parsedLimit = 100
				}
				limit = parsedLimit
			}
		}

		if cursorString != "" {
			parsedCursor, err := strconv.Atoi(cursorString)
			if err != nil {
				http.Error(w, "Invalid cursor", http.StatusBadRequest)
				return
			}
			cursor = parsedCursor
		}

		items := a.storage.GetPage(cursor, limit)
		next_cursor := func() string {
			if len(items) < limit {
				return ""
			}
			return strconv.Itoa(cursor + limit)
		}()

		projectsResponse := struct {
			Items      []projectItem `json:"items"`
			NextCursor string        `json:"next_cursor"`
		}{
			Items:      items,
			NextCursor: next_cursor,
		}

		writeJson(w, projectsResponse)

		_ = limitString
		_ = cursorString
		_ = limit
		_ = cursor
		return
	}
}

func (a *App) PostProjects(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()

	idemKey := r.Header.Get("Idempotency-Key")
	if idemKey != "" {
		a.idemStoreMux.Lock()
		v, ok := a.idemStore[idemKey]
		if ok {
			a.idemStoreMux.Unlock()
			w.WriteHeader(http.StatusCreated)
			writeJson(w, v)
			return
		}
	} else {
		a.idemStoreMux.Unlock()
		w.Header().Set("Idempotency-Key", idemKey)
		http.Error(w, "Idempotency-Key is required", http.StatusBadRequest)
		return
	}

	var p projectItem
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	//validate name
	p.Name = strings.TrimSpace(p.Name)

	if len(p.Name) > 100 {
		http.Error(w, "Name must be at most 100 characters", http.StatusBadRequest)
		return
	}

	if p.Name == "" {
		http.Error(w, "Name is required", http.StatusBadRequest)
		return
	}

	res, err := a.storage.Add(p)
	if err != nil {
		http.Error(w, "Failed to add project", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
	writeJson(w, res)

	if idemKey != "" {
		a.idemStore[idemKey] = res
		a.idemStoreMux.Unlock()
	}

}

func writeJson(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Failed to encode JSON"})
		return
	}
}
