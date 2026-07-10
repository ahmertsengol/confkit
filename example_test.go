package confkit_test

import (
	"fmt"
	"os"

	conf "github.com/ahmertsengol/confkit"
)

func ExampleLoad() {
	type Config struct {
		Port        int    `conf:"PORT"`
		DatabaseURL string `conf:"DATABASE_URL"`
		Env         string `conf:"ENV"`
	}

	cfg, err := conf.Load[Config](
		conf.Contract(
			conf.Int("PORT").Default(8080).Min(1).Max(65535),
			conf.String("DATABASE_URL").Required().URL(),
			conf.Enum("ENV", "development", "staging", "production").Default("development"),
		),
		conf.WithSource(conf.MapSource(map[string]string{
			"DATABASE_URL": "https://db.example.com/app",
		})),
	)
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Printf("%d %s %s\n", cfg.Port, cfg.DatabaseURL, cfg.Env)
	// Output:
	// 8080 https://db.example.com/app development
}

func ExampleWriteExample() {
	contract := conf.Contract(
		conf.Int("PORT").Default(8080).Desc("HTTP server port"),
		conf.String("DATABASE_URL").Required().URL().Desc("Primary database connection URL"),
	)

	_ = conf.WriteExample(contract, os.Stdout)
	// Output:
	// # HTTP server port
	// PORT=8080
	//
	// # Primary database connection URL
	// DATABASE_URL=
}
