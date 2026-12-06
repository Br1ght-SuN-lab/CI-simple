package main

import (
	"ci-simple/internal/infrastructure"
	"log"
	"net/http"
	"time"
)

func main() {
	role := infrastructure.Env("ROLE", "gateway")
	handler := infrastructure.Handler(role, infrastructure.Env("DATA_DIR", "data/"+role), infrastructure.Env("STORE_URL", "http://localhost:8081"), infrastructure.Env("ANALYZE_URL", "http://localhost:8082"))
	mux := http.NewServeMux()
	mux.Handle("/", handler)
	if role == "gateway" {
		mux.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" {
				handler.ServeHTTP(w, r)
				return
			}
			http.ServeFile(w, r, "web/index.html")
		}))
	}
	server := http.Server{Addr: ":" + infrastructure.Env("PORT", "8080"), Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 40 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("starting %s on %s", role, server.Addr)
	log.Fatal(server.ListenAndServe())
}
