package service

import (
	"jobradar/internal/vacancy/model"
	"jobradar/internal/vacancy/repository"
	"testing"
)

func TestRank(t *testing.T) {
	for _, v := range []struct {
		j    model.Job
		want int
	}{{model.Job{Source: "hh.uz"}, 0}, {model.Job{Status: "tafsilot ochilmadi"}, 1}, {model.Job{Source: "Telegram @uzdev_jobs"}, 2}} {
		if got := Rank(v.j); got != v.want {
			t.Errorf("got %d want %d", got, v.want)
		}
	}
}

func TestSearchFilters(t *testing.T) {
	yandex, _ := repository.FindCompany("yandex")
	for _, tc := range []struct {
		name                   string
		country                model.Country
		format, tech, employer string
		filter                 Filter
		want                   bool
	}{
		{"Russian remote", model.Russia, model.Online, "Go", "Яндекс", Filter{Tech: "Go", Country: model.Russia}, true},
		{"Russian office", model.Russia, model.Office, "Go", "Яндекс", Filter{Tech: "Go", Country: model.Russia}, false},
		{"Russian hybrid", model.Russia, model.Hybrid, "Go", "Yandex", Filter{Tech: "Go", Country: model.Russia}, false},
		{"wrong country", model.Russia, model.Online, "Go", "Yandex", Filter{Tech: "Go", Country: model.Uzbekistan}, false},
		{"Uzbek office", model.Uzbekistan, model.Office, "PHP", "Uzum", Filter{Tech: "PHP", Country: model.Uzbekistan}, true},
		{"wrong tech", model.Uzbekistan, model.Office, "PHP", "Uzum", Filter{Tech: "Go", Country: model.Uzbekistan}, false},
		{"company alias", model.Russia, model.Online, "Go", "Яндекс 360", Filter{Company: "yandex"}, true},
		{"different company", model.Uzbekistan, model.Office, "PHP", "Uzum", Filter{Company: "yandex"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			j := model.Job{Active: true, URL: "https://hh.ru/vacancy/1", Country: tc.country, Format: tc.format,
				Lang: tc.tech, Title: "Vakansiya Yandex", Company: tc.employer}
			if got := matches(j, tc.filter, yandex); got != tc.want {
				t.Fatalf("matches = %v, want %v", got, tc.want)
			}
		})
	}
}
