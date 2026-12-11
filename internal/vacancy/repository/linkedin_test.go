package repository

import (
	"io"
	"jobradar/internal/vacancy/model"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestLinkedInSearchReturnsDirectRemoteVacancies(t *testing.T) {
	t.Setenv("BRAVE_API_KEY", "test-key")
	a := New("test")
	a.client.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query().Get("q")
		want := "golang Yandex Russia site:linkedin.com/jobs/view/"
		if r.URL.Host != "api.search.brave.com" || r.Header.Get("X-Subscription-Token") != "test-key" ||
			q != want {
			t.Errorf("unexpected provider query: %s", r.URL)
		}
		body := `{"web":{"results":[
			{"title":"Yandex hiring Golang Developer in Russia | LinkedIn","url":"https://ru.linkedin.com/jobs/view/go-developer-1001?tracking=old","description":"Fully remote. Contact gojobs@example.com"},
			{"title":"Golang Developer at Yandex — Moscow, Russia | LinkedIn Jobs","url":"https://ru.linkedin.com/jobs/view/go-onsite-1002","description":"On-site in Moscow"},
			{"title":"Golang Developer at Yandex — Tashkent, Uzbekistan | LinkedIn Jobs","url":"https://uz.linkedin.com/jobs/view/go-tashkent-1003","description":"Remote"},
			{"title":"Golang Developer at Yandex — Moscow, Russia | LinkedIn Jobs","url":"https://ru.linkedin.com/jobs/view/go-closed-1004","description":"Remote. No longer accepting applications."},
			{"title":"Golang Developer at Yandex — Moscow, Russia | LinkedIn Jobs","url":"https://linkedin.com.example/jobs/view/go-developer-1005","description":"Remote"},
			{"title":"Golang Developer at Yandex — Moscow, Russia | LinkedIn Jobs","url":"https://www.linkedin.com/jobs/search/?id=1006","description":"Remote"},
			{"title":"Компания Яндекс нанимает на должность «Golang разработчик» в регионе Москва, Россия | LinkedIn","url":"https://ru.linkedin.com/jobs/view/go-developer-1007","description":"Работа полностью удалённо."},
			{"title":"Компания Яндекс нанимает на должность «Golang разработчик» в регионе Россия | LinkedIn","url":"https://ru.linkedin.com/jobs/view/go-developer-1008","description":"Заявки на эту вакансию больше не принимаются. Удалённая работа."},
			{"title":"Golang Developer at Yandex — Russia | LinkedIn Jobs","url":"https://ru.linkedin.com/jobs/view/go-developer-1009","description":"Hybrid: office and remote."},
			{"title":"Golang Developer at Yandex — Russia | LinkedIn Jobs","url":"https://ru.linkedin.com/jobs/view/go-developer-1010","description":"Join our engineering team."}
		]}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	yandex, _ := FindCompany("yandex")
	jobs, err := a.LinkedIn(model.Russia, "Go", yandex)
	if err != nil || len(jobs) != 2 {
		t.Fatalf("jobs=%v err=%v", jobs, err)
	}
	j := jobs[0]
	if j.Title != "Golang Developer" || j.Company != "Yandex" || j.Format != model.Online ||
		j.Country != model.Russia || j.Contact != "gojobs@example.com" || j.URL != "https://ru.linkedin.com/jobs/view/go-developer-1001" {
		t.Fatalf("job=%+v", j)
	}
	j = jobs[1]
	if j.ID != "linkedin:1007" || j.Title != "Golang разработчик" || j.Company != "Яндекс" ||
		j.Location != "Moskva" || j.Format != model.Online || j.Country != model.Russia {
		t.Fatalf("localized job=%+v", j)
	}
}

func TestLinkedInSearchURLPreservesFilters(t *testing.T) {
	uzum, _ := FindCompany("uzum")
	for _, tc := range []struct {
		country                    model.Country
		tech                       string
		company                    Company
		keywords, location, remote string
	}{
		{model.Uzbekistan, "Go", Company{}, "golang", "Uzbekistan", ""},
		{model.Uzbekistan, "PHP", Company{}, "php", "Uzbekistan", ""},
		{model.Russia, "Go", Company{}, "golang", "Russia", "2"},
		{model.Russia, "PHP", Company{}, "php", "Russia", "2"},
		{model.Uzbekistan, "PHP", uzum, "php Uzum", "Uzbekistan", ""},
	} {
		u, err := url.Parse(LinkedInSearchURL(tc.country, tc.tech, tc.company))
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if q.Get("keywords") != tc.keywords || q.Get("location") != tc.location || q.Get("f_WT") != tc.remote {
			t.Errorf("unexpected LinkedIn URL for %s, %s: %s", tc.country, tc.tech, u)
		}
	}
}
