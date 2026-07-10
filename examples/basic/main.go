package main

import (
	"fmt"
	"log"
	"os"

	conf "github.com/ahmertsengol/confkit"
)

type Config struct {
	Port        int    `conf:"PORT"`
	DatabaseURL string `conf:"DATABASE_URL"`
	JWTSecret   string `conf:"JWT_SECRET"`
	Env         string `conf:"ENV"`
}

func main() {
	contract := conf.Contract(
		conf.Int("PORT").Default(8080).Min(1).Max(65535).Desc("HTTP server port"),
		conf.String("DATABASE_URL").Required().URL().Desc("Primary database connection URL"),
		conf.String("JWT_SECRET").Required().Min(32).Secret().Desc("JWT signing secret"),
		conf.Enum("ENV", "development", "staging", "production").Default("development"),
	)

	cfg, err := conf.Load[Config](contract, conf.WithDotEnv(".env"))
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("starting %s on port %d\n", cfg.Env, cfg.Port)

	if len(os.Args) > 1 && os.Args[1] == "docs" {
		if err := conf.WriteMarkdown(contract, os.Stdout); err != nil {
			log.Fatal(err)
		}
	}
}
