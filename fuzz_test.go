package confkit_test

import (
	"testing"

	conf "github.com/ahmertsengol/confkit"
)

func FuzzLoadIntField(f *testing.F) {
	f.Add("8080")
	f.Add("abc")
	f.Add("")
	f.Add("65536")

	type config struct {
		Port int `conf:"PORT"`
	}
	contract := conf.Contract(conf.Int("PORT").Required().Min(1).Max(65535))

	f.Fuzz(func(t *testing.T, raw string) {
		_, _ = conf.Load[config](
			contract,
			conf.WithSource(conf.MapSource(map[string]string{"PORT": raw})),
		)
	})
}
