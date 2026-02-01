package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"api-notification-system/internal/server"
	"api-notification-system/internal/store"
	"api-notification-system/internal/worker"
)

func main() {
	cfg := LoadConfig()

	st, err := store.New(cfg.DBPath)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	defer st.Close()

	srv := server.New(st)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /notify", srv.HandleNotify)
	mux.HandleFunc("GET /tasks/{id}", srv.HandleGetTask)
	mux.HandleFunc("GET /tasks", srv.HandleListTasks)

	wk := worker.New(st, cfg.MaxRetries, cfg.RequestTimeout, cfg.WorkerInterval)
	go wk.Start()
	defer wk.Stop()

	httpSrv := &http.Server{Addr: cfg.HTTPAddr, Handler: mux}
	go func() {
		log.Printf("http listen %s", cfg.HTTPAddr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("http: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutting down...")
	_ = httpSrv.Shutdown(context.Background())
}
