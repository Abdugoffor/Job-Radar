package handler

import (
	"jobradar/internal/vacancy/model"
	"jobradar/internal/vacancy/service"
	"strings"
	"testing"
)

func TestResultMessagesSendEachVacancySeparately(t *testing.T) {
	r := snapshot{Result: model.Result{
		Title: "Go · O‘zbekiston", SitesChecked: 6,
		Jobs: []model.Job{
			{Title: "Senior Go <Backend>", Company: "Uzum & Co", Lang: "Go", Country: model.Uzbekistan,
				Location: "Toshkent", Format: model.Online, Source: "Uzum Careers",
				URL: "https://people.uzum.com/career/ru/vacancies/2920?x=1&y=2", Description: "long vacancy description"},
			{Title: "Go developer", Company: "Example", Lang: "Go", Country: model.Uzbekistan,
				Contact: "@public_hr", Source: "Telegram @uzdev_jobs", URL: "https://t.me/uzdev_jobs/420"},
		},
	}, filter: service.Filter{Tech: "Go", Country: model.Uzbekistan}}
	messages := resultMessages("1", 0, r)
	if len(messages) != 3 {
		t.Fatalf("want a summary and two separate vacancies, got %d messages", len(messages))
	}
	for i, wantFields := range [][]string{
		{"6 ta sayt tekshirildi · 2 ta vakansiya topildi"},
		{"Senior Go &lt;Backend&gt; — Uzum &amp; Co", "Til: Go\nToshkent · Onlayn · Oylik: –\nKontakt: –",
			`Manba: <a href="https://people.uzum.com/career/ru/vacancies/2920?x=1&amp;y=2">Uzum Careers</a>`},
		{"Go developer", "Kontakt: @public_hr", `Manba: <a href="https://t.me/uzdev_jobs/420">Telegram @uzdev_jobs</a>`},
	} {
		for _, want := range wantFields {
			if !strings.Contains(messages[i].text, want) {
				t.Errorf("message %d is missing %q: %s", i, want, messages[i].text)
			}
		}
	}
	if strings.Contains(messages[0].text, "Manba:") ||
		strings.Count(messages[1].text, "Manba:") != 1 || strings.Count(messages[2].text, "Manba:") != 1 ||
		strings.Contains(messages[1].text, "long vacancy description") {
		t.Fatalf("unexpected combined results: %+v", messages)
	}
	if got := messages[2].buttons[0][0].Data; got != "menu" {
		t.Fatalf("last message button = %s", got)
	}
}

func TestZeroResultsStillShowSiteCount(t *testing.T) {
	messages := resultMessages("1", 0, snapshot{Result: model.Result{SitesChecked: 4}})
	if len(messages) != 1 || !strings.Contains(messages[0].text, "4 ta sayt tekshirildi · 0 ta vakansiya topildi") {
		t.Fatal(messages)
	}
}

func TestResultMessagesKeepsPagination(t *testing.T) {
	r := snapshot{Result: model.Result{Jobs: make([]model.Job, pageSize+1), LinkedInChecked: true}}
	first := resultMessages("3", 0, r)
	second := resultMessages("3", 1, r)
	if len(first) != pageSize+1 || len(second) != 2 {
		t.Fatalf("unexpected page lengths: %d and %d", len(first), len(second))
	}
	if next := first[len(first)-1].buttons[0][0].Data; next != "page:3:1" {
		t.Fatalf("next button = %s", next)
	}
	if previous := second[1].buttons[0][0].Data; previous != "page:3:0" || !strings.HasPrefix(second[1].text, "<b>5.") {
		t.Fatalf("unexpected second page: %+v", second)
	}
}
