package routing

import (
	"encoding/json"
	"net/http"
)

type App struct {
	http.ServeMux
}

func NewServer() *App {
	app := &App{
		ServeMux: *http.NewServeMux(),
	}

	v1 := NewAppV1()
	v2 := NewAppV2()

	app.Handle("/v1/", http.StripPrefix("/v1", v1))
	app.Handle("/v2/", http.StripPrefix("/v2", v2))

	return app
}

type AppV1 struct {
	http.ServeMux
}

func NewAppV1() *AppV1 {
	this := &AppV1{
		ServeMux: *http.NewServeMux(),
	}

	this.HandleFunc("POST /method", func(w http.ResponseWriter, r *http.Request) {

		dec := json.NewDecoder(r.Body)
		var data map[string]string
		if err := dec.Decode(&data); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		for key, value := range data {
			data[key] = value + "_modified"
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(data)
	})

	return this
}

type AppV2 struct {
	http.ServeMux
}

func NewAppV2() *AppV2 {
	this := &AppV2{
		ServeMux: *http.NewServeMux(),
	}

	this.HandleFunc("GET /method", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{
			"data": "method",
		})
	})

	return this
}
