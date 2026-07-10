package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	conf "github.com/ahmertsengol/confkit"
)

type Config struct {
	Port         int           `conf:"PORT"`
	ReadTimeout  time.Duration `conf:"READ_TIMEOUT"`
	WriteTimeout time.Duration `conf:"WRITE_TIMEOUT"`
	Env          string        `conf:"ENV"`
}

func main() {
	cfg, err := conf.Load[Config](conf.Contract(
		conf.Int("PORT").Default(8080).Min(1).Max(65535).Desc("HTTP listen port"),
		conf.Duration("READ_TIMEOUT").Default(5*time.Second).Min(time.Second).Desc("HTTP read timeout"),
		conf.Duration("WRITE_TIMEOUT").Default(10*time.Second).Min(time.Second).Desc("HTTP write timeout"),
		conf.Enum("ENV", "development", "staging", "production").Default("development"),
	), conf.WithDotEnv(".env"))
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})

	server := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Port),
		Handler:      mux,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
	}
	log.Printf("starting %s server on %s", cfg.Env, server.Addr)
	log.Fatal(server.ListenAndServe())
}
