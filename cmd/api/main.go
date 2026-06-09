package main

import (
	"bank-api/internal/config"
	"bank-api/internal/handler"
	"bank-api/internal/middleware"
	"bank-api/internal/repository"
	"bank-api/internal/scheduler"
	"bank-api/internal/service"
	"context"
	"database/sql"
	"github.com/gorilla/mux"
	_ "github.com/lib/pq"
	"github.com/sirupsen/logrus"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	cfg, e := config.Load()
	if e != nil {
		panic(e)
	}
	log := logrus.New()
	lvl, _ := logrus.ParseLevel(cfg.LogLevel)
	log.SetLevel(lvl)
	db, e := sql.Open("postgres", cfg.DatabaseURL)
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	if e = db.Ping(); e != nil {
		log.Fatal(e)
	}
	r := repository.New(db, cfg.CardPGPKey)
	s := service.New(r, cfg)
	h := handler.New(s)
	router := mux.NewRouter()
	router.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"status":"ok"}`)) }).Methods("GET")
	router.HandleFunc("/register", h.Register).Methods("POST")
	router.HandleFunc("/login", h.Login).Methods("POST")
	p := router.PathPrefix("").Subrouter()
	p.Use(middleware.Auth(cfg.JWTSecret))
	p.HandleFunc("/accounts", h.CreateAccount).Methods("POST")
	p.HandleFunc("/accounts", h.Accounts).Methods("GET")
	p.HandleFunc("/accounts/{id:[0-9]+}/deposit", h.Deposit).Methods("POST")
	p.HandleFunc("/transfer", h.Transfer).Methods("POST")
	p.HandleFunc("/cards", h.CreateCard).Methods("POST")
	p.HandleFunc("/cards", h.Cards).Methods("GET")
	p.HandleFunc("/cards/{id:[0-9]+}/pay", h.CardPay).Methods("POST")
	p.HandleFunc("/credits", h.Credit).Methods("POST")
	p.HandleFunc("/credits/{creditId:[0-9]+}/schedule", h.Schedule).Methods("GET")
	p.HandleFunc("/analytics", h.Analytics).Methods("GET")
	p.HandleFunc("/accounts/{accountId:[0-9]+}/predict", h.Predict).Methods("GET")
	p.HandleFunc("/cbr/rate", h.CBR).Methods("GET")
	ctx, cancel := context.WithCancel(context.Background())
	scheduler.Start(ctx, r, cfg.SchedulerInterval, log)
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: router, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Infof("listening on :%s", cfg.Port)
		if e := srv.ListenAndServe(); e != nil && e != http.ErrServerClosed {
			log.Fatal(e)
		}
	}()
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	cancel()
	c, cancelTimeout := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelTimeout()
	srv.Shutdown(c)
}
