package repository

import (
	"io"
	"jobradar/internal/vacancy/model"
	"net/http"
	"strings"
	"testing"
)

func TestSiteFollowsPagesAndReturnsDirectVacancies(t *testing.T) {
	a := New("test")
	a.client.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Path {
		case "/vacancies":
			if r.URL.Query().Get("q") != "golang" {
				t.Errorf("lost search filter: %s", r.URL)
			}
			if r.URL.Query().Get("page") == "2" {
				body = `<a href="/vacancies/10?tracking=page2">Senior Go Developer</a>
					<a href="/vacancies/11">Go Developer</a>`
			} else {
				body = `<a href="?q=php&amp;page=2">Keyingi</a>`
			}
		case "/vacancies/10":
			body = `<script type="application/ld+json">{
				"@type": "JobPosting", "title": "Senior Go Developer", "description": "Backend role",
				"hiringOrganization": {"name": "RWB"}, "jobLocationType": "TELECOMMUTE",
				"jobLocation": {"address": {"addressLocality": "Москва", "addressCountry": "Россия"}}
			}</script>`
		case "/vacancies/11":
			body = `<h1>Go Developer</h1><main>Москва. Работа в офисе.</main>`
		default:
			t.Errorf("unexpected request: %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	jobs, err := a.Site(Sites[7])
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs=%v err=%v", jobs, err)
	}
	job := jobs[0]
	if job.URL != "https://career.habr.com/vacancies/10" || job.Company != "RWB" ||
		job.Country != model.Russia || job.Format != model.Online || job.Location != "Moskva" {
		t.Fatalf("job=%+v", job)
	}
}

func TestHHPublicRSSFallback(t *testing.T) {
	t.Setenv("HH_API_TOKEN", "")
	a := New("test")
	a.client.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "hh.ru" || r.URL.Query().Get("work_format") != "REMOTE" {
			t.Errorf("unexpected request: %s", r.URL)
		}
		if r.URL.Path == "/search/vacancy" {
			return &http.Response{StatusCode: 403, Body: http.NoBody}, nil
		}
		body := `<rss version="2.0"><channel><item>
			<title>Go Developer</title><link>https://hh.ru/vacancy/42</link><pubDate>2026-12-01</pubDate>
			<description><![CDATA[<p>Вакансия компании: Яндекс</p><p>Регион: Москва</p><p>Доход: от 160 000 ₽</p>]]></description>
			</item><item><title>Go Developer</title><link>https://hh.ru/search/vacancy</link></item></channel></rss>`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	jobs, warning := a.HH("113", "Go")
	if warning == nil || len(jobs) != 1 {
		t.Fatalf("jobs=%v warning=%v", jobs, warning)
	}
	j := jobs[0]
	if j.ID != "hh:42" || j.URL != "https://hh.ru/vacancy/42" || j.Location != "Москва" ||
		j.Company != "Яндекс" || j.Country != model.Russia || j.Format != model.Online || j.Salary != "от 160 000 ₽" {
		t.Fatalf("job=%+v", j)
	}
}

func TestYandexUsesJobLocationAndFormat(t *testing.T) {
	a := New("test")
	a.client.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		body := `<h1>Разработчик бэкенда в Яндекс Go</h1><ul class="TagsList_tags">
			<li>Москва</li><li>Ташкент</li><li>Гибридный</li><li>Go</li></ul>
			<main>Развитие продукта.</main>`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	link := "https://yandex.ru/jobs/vacancies/backend-12345"
	job, err := a.webJob(Sites[9], link, true)
	if err != nil || job.Country != model.Uzbekistan || job.Location != "Toshkent" || job.Format != model.Hybrid || job.Company != "Yandex" {
		t.Fatalf("job=%+v err=%v", job, err)
	}
	if _, err := a.webJob(Sites[4], link, true); err != errUnmatched {
		t.Fatalf("Russian hybrid should be excluded: %v", err)
	}
}
