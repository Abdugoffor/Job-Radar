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
		if r.URL.Host != "api.search.brave.com" || r.Header.Get("X-Subscription-Token") != "test-key" ||
			!strings.Contains(q, "site:linkedin.com/jobs/view/") || !strings.Contains(q, "Russia") ||
			!strings.Contains(q, "remote") || !strings.Contains(q, "Yandex") {
			t.Errorf("unexpected provider query: %s", r.URL)
		}
		body := `{"web":{"results":[
			{"title":"Yandex hiring Golang Developer in Russia | LinkedIn","url":"https://ru.linkedin.com/jobs/view/go-developer-1001?tracking=old","description":"Fully remote. Contact gojobs@example.com"},
			{"title":"Golang Developer at Yandex — Moscow, Russia | LinkedIn Jobs","url":"https://ru.linkedin.com/jobs/view/go-onsite-1002","description":"On-site in Moscow"},
			{"title":"Golang Developer at Yandex — Tashkent, Uzbekistan | LinkedIn Jobs","url":"https://uz.linkedin.com/jobs/view/go-tashkent-1003","description":"Remote"},
			{"title":"Golang Developer at Yandex — Moscow, Russia | LinkedIn Jobs","url":"https://ru.linkedin.com/jobs/view/go-closed-1004","description":"Remote. No longer accepting applications."},
			{"title":"Golang Developer at Yandex — Moscow, Russia | LinkedIn Jobs","url":"https://linkedin.com.example/jobs/view/go-developer-1005","description":"Remote"},
			{"title":"Golang Developer at Yandex — Moscow, Russia | LinkedIn Jobs","url":"https://www.linkedin.com/jobs/search/?id=1006","description":"Remote"}
		]}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	yandex, _ := FindCompany("yandex")
	jobs, err := a.LinkedIn(model.Russia, "Go", yandex)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs=%v err=%v", jobs, err)
	}
	j := jobs[0]
	if j.Title != "Golang Developer" || j.Company != "Yandex" || j.Format != model.Online ||
		j.Country != model.Russia || j.Contact != "gojobs@example.com" || j.URL != "https://ru.linkedin.com/jobs/view/go-developer-1001" {
		t.Fatalf("job=%+v", j)
	}
}

func TestLinkedInSearchURLPreservesFilters(t *testing.T) {
	uzum, _ := FindCompany("uzum")
	u, err := url.Parse(LinkedInSearchURL(model.Russia, "PHP", uzum))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("location") != "Russia" || q.Get("f_WT") != "2" ||
		!strings.Contains(q.Get("keywords"), "PHP") || !strings.Contains(q.Get("keywords"), "Uzum") {
		t.Fatal(u)
	}
}
