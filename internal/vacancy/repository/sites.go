package repository

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"jobradar/internal/vacancy/model"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Site struct {
	Name, List, Company, Tech string
	Detail                    *regexp.Regexp
	Country                   model.Country
}

var (
	epamPath   = regexp.MustCompile(`^/careers/job-listings/job\.[^/]+/?$`)
	uzumPath   = regexp.MustCompile(`^/career/(?:ru|uz)/vacancies/[0-9]+/?$`)
	ozonPath   = regexp.MustCompile(`^/vacancies/[^/]+/?$`)
	yandexPath = regexp.MustCompile(`^/jobs/vacancies/[^/]+-[0-9]+/?$`)
	rwbPath    = regexp.MustCompile(`^/(?:vacancies|vacancy|jobs)/[^/]+/?$`)
	habrPath   = regexp.MustCompile(`^/vacancies/[0-9]+/?$`)
)

var Sites = []Site{
	{"EPAM Careers", "https://www.epam.com/careers/job-listings", "epam", "", epamPath, ""},
	{"Uzum Careers", "https://people.uzum.com/career/ru/vacancies?directions=dev", "uzum", "", uzumPath, model.Uzbekistan},
	{"Ozon Tech", "https://ozon.tech/vacancies/?techs=Go", "ozon", "Go", ozonPath, model.Russia},
	{"Ozon Tech", "https://ozon.tech/vacancies/?techs=PHP", "ozon", "PHP", ozonPath, model.Russia},
	{"Yandex Jobs", "https://yandex.ru/jobs/vacancies?text=go", "yandex", "Go", yandexPath, model.Russia},
	{"Yandex Jobs", "https://yandex.ru/jobs/vacancies?text=php", "yandex", "PHP", yandexPath, model.Russia},
	{"Wildberries / RWB Careers", "https://career.rwb.ru/?directionId=3", "rwb", "", rwbPath, model.Russia},
	{"Habr Career", "https://career.habr.com/vacancies?q=golang", "", "Go", habrPath, ""},
	{"Habr Career", "https://career.habr.com/vacancies?q=php", "", "PHP", habrPath, ""},
	{"Yandex Jobs", "https://yandex.ru/jobs/vacancies/?cities=tashkent&text=go", "yandex", "Go", yandexPath, model.Uzbekistan},
	{"Yandex Jobs", "https://yandex.ru/jobs/vacancies/?cities=tashkent&text=php", "yandex", "PHP", yandexPath, model.Uzbekistan},
}

var (
	errClosed       = errors.New("vakansiya yopilgan")
	errUnmatched    = errors.New("mos vakansiya emas")
	mainRE          = regexp.MustCompile(`(?is)<main\b[^>]*>(.*?)</main>`)
	articleRE       = regexp.MustCompile(`(?is)<article\b[^>]*>(.*?)</article>`)
	noiseRE         = regexp.MustCompile(`(?is)<(?:script|style|nav|footer|header)\b[^>]*>.*?</(?:script|style|nav|footer|header)>`)
	ldJSON          = regexp.MustCompile(`(?is)<script\b[^>]*type\s*=\s*["']application/ld\+json["'][^>]*>(.*?)</script\s*>`)
	habrCompanyRE   = regexp.MustCompile(`(?is)<a\b[^>]*href=["'](?:https://career\.habr\.com)?/companies/[^/"'?#]+/?["'][^>]*>(.*?)</a>`)
	uzumTitleRE     = regexp.MustCompile(`(?is)<h2\b[^>]*\bclass=["'][^"']*vacancy-hero_title[^"']*["'][^>]*>(.*?)</h2>`)
	hhEmployerRE    = regexp.MustCompile(`(?is)<a\b[^>]*data-qa=["']vacancy-company-name["'][^>]*>(.*?)</a>`)
	hhAddressRE     = regexp.MustCompile(`(?is)<span\b[^>]*data-qa=["']vacancy-view-raw-address["'][^>]*>(.*?)</span>`)
	hhFormatRE      = regexp.MustCompile(`(?is)<(?:div|p|span)\b[^>]*data-qa=["']work-formats-text["'][^>]*>(.*?)</(?:div|p|span)>`)
	hhSalaryRE      = regexp.MustCompile(`(?is)<div\b[^>]*data-qa=["']vacancy-salary["'][^>]*>(.*?)</div>`)
	hhDateRE        = regexp.MustCompile(`(?i)(?:itemprop=["']datePosted["'][^>]*content|datetime)=["']([^"']+)["']`)
	uzumLocationRE  = regexp.MustCompile(`(?is)<p\b[^>]*class=["'][^"']*vacancy-hero_description[^"']*["'][^>]*>(.*?)</p>`)
	uzumCardRE      = regexp.MustCompile(`(?is)\bdata-analytics-props=["']([^"']+)["']`)
	yandexTagsRE    = regexp.MustCompile(`(?is)<ul\b[^>]*class=["'][^"']*TagsList[^"']*["'][^>]*>(.*?)</ul>`)
	yandexProductRE = regexp.MustCompile(`(?i)(?:яндекс|yandex)\s+go\b`)
)

type posting struct {
	Type                                                          string `json:"@type"`
	Title, Description, DatePosted, ValidThrough, JobLocationType string
	HiringOrganization                                            struct{ Name string }
	BaseSalary                                                    json.RawMessage
	JobLocation                                                   json.RawMessage
	ApplicantLocationRequirements                                 json.RawMessage
	Graph                                                         []json.RawMessage `json:"@graph"`
}

func findPosting(data json.RawMessage) posting {
	var entry posting
	if json.Unmarshal(data, &entry) == nil {
		if entry.Type == "JobPosting" {
			return entry
		}
		for _, item := range entry.Graph {
			if match := findPosting(item); match.Type != "" {
				return match
			}
		}
		return posting{}
	}
	var items []json.RawMessage
	if json.Unmarshal(data, &items) == nil {
		for _, item := range items {
			if match := findPosting(item); match.Type != "" {
				return match
			}
		}
	}
	return posting{}
}

func (a *Repository) webJob(s Site, href string, listed bool) (Job, error) {
	b, final, err := a.fetchPage(href)
	if err != nil {
		if errors.Is(err, statusError(http.StatusNotFound)) || errors.Is(err, statusError(http.StatusGone)) {
			return Job{}, errClosed
		}
		return Job{}, err
	}
	original, _ := url.Parse(href)
	if final.Scheme != "https" || !s.sameHost(original.Host, final.Host) || !s.Detail.MatchString(final.Path) ||
		strings.TrimRight(final.Path, "/") != strings.TrimRight(original.Path, "/") {
		return Job{}, errUnmatched
	}
	raw := string(b)
	var meta posting
	for _, match := range ldJSON.FindAllStringSubmatch(raw, -1) {
		meta = findPosting(json.RawMessage(match[1]))
		if meta.Type != "" {
			break
		}
	}
	title := compact(plain(meta.Title))
	if title == "" {
		titleRE := h1RE
		if s.Company == "uzum" {
			titleRE = uzumTitleRE
		}
		if m := titleRE.FindStringSubmatch(raw); len(m) > 1 {
			title = compact(plain(m[1]))
		}
	}
	page := plain(contentHTML(raw))
	if closeRE.MatchString(page) {
		return Job{}, errClosed
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if deadline, err := time.Parse(layout, meta.ValidThrough); err == nil {
			if layout == "2006-01-02" {
				deadline = deadline.Add(24 * time.Hour)
			}
			if time.Now().After(deadline) {
				return Job{}, errClosed
			}
			break
		}
	}
	desc := plain(meta.Description)
	if desc == "" {
		desc = page
	}
	techTitle := title
	var yandexTags string
	if s.Company == "yandex" {
		techTitle = yandexProductRE.ReplaceAllString(title, "")
		if m := yandexTagsRE.FindStringSubmatch(raw); len(m) > 1 {
			yandexTags = plain(m[1])
		}
	}
	tech := languages(techTitle + "\n" + yandexTags)
	if tech == "" {
		if s.Company == "yandex" {
			tech = languages(yandexProductRE.ReplaceAllString(desc, ""))
		} else {
			tech = languages(desc)
		}
	}
	if !isRole(title) || tech == "" || s.Tech != "" && !strings.Contains(tech, s.Tech) {
		return Job{}, errUnmatched
	}
	if s.Detail == hhPublicPath {
		return s.hhWebJob(raw, page, final, title, tech)
	}
	locationText := string(meta.JobLocation)
	if s.Company == "uzum" {
		if m := uzumLocationRE.FindStringSubmatch(raw); len(m) > 1 {
			locationText = plain(m[1])
		}
	}
	if yandexTags != "" {
		locationText = yandexTags
	}
	country, city := jobLocationIn(locationText, s.Country)
	if country == "" {
		country, city = jobLocation(locationText)
	}
	if s.Company == "yandex" && s.Country == model.Uzbekistan && country != model.Uzbekistan {
		return Job{}, errUnmatched
	}
	if country == "" && !otherCountry(locationText) {
		country, city = jobLocation(title)
		if country == "" && !otherCountry(title) {
			country, city = jobLocation(string(meta.ApplicantLocationRequirements))
			if country == "" && !otherCountry(string(meta.ApplicantLocationRequirements)) {
				country, city = jobLocation(desc)
				if country == "" && !otherCountry(desc) {
					country = s.Country
				}
			}
		}
	}
	format := workFormat(locationText)
	if format == "" {
		format = workFormat(desc)
	}
	if strings.EqualFold(meta.JobLocationType, "TELECOMMUTE") {
		format = model.Online
	} else if s.Name == "Habr Career" && format != model.Hybrid && has(page, "можно удалённо", "можно удаленно") {
		format = model.Online
	}
	if country == "" || country == model.Russia && format != model.Online {
		return Job{}, errUnmatched
	}
	company := compact(plain(meta.HiringOrganization.Name))
	if company == "" {
		if known, ok := FindCompany(s.Company); ok {
			company = known.Name
		} else if m := habrCompanyRE.FindStringSubmatch(contentHTML(raw)); len(m) > 1 {
			company = compact(plain(m[1]))
		}
	}
	status := "Vakansiya sahifasi ochildi"
	if !listed {
		status = "Qidiruv natijasi; faol ekani tasdiqlanmagan"
	}
	return Job{
		ID: "web:" + key(href), Title: title, Company: company, Lang: tech, Level: level(title),
		Salary: postingSalary(meta.BaseSalary, desc), Format: format, Country: country, Location: city, Source: s.Name, URL: href,
		Contact: cut(strings.Join(contactRE.FindAllString(desc, 4), ", "), 300), Description: desc,
		Published: meta.DatePosted, Status: status, Active: true,
	}, nil
}

func (a *Repository) Site(s Site) ([]Job, error) {
	base, _ := url.Parse(s.List)
	pages := map[string]bool{s.List: true}
	seen := map[string]bool{}
	queue := []string{s.List}
	var links []string
	var warnings []error
	listRead := false
	for len(queue) > 0 {
		listing := queue[0]
		queue = queue[1:]
		b, final, err := a.fetchPage(listing)
		if err != nil {
			warnings = append(warnings, err)
			continue
		}
		if !s.sameHost(base.Host, final.Host) {
			warnings = append(warnings, errors.New("ro‘yxat boshqa saytga yo‘naltirildi"))
			continue
		}
		if has(plain(contentHTML(string(b))), "ничего не найдено", "вакансии не найдены", "нет вакансий",
			"no vacancies", "no jobs found", "no results found", "vakansiya topilmadi") {
			listRead = true
		}
		for _, m := range anchorRE.FindAllStringSubmatch(string(b), -1) {
			href := resolve(final.String(), m[1])
			if href == "" {
				continue
			}
			u, _ := url.Parse(href)
			if !s.sameHost(base.Host, u.Host) {
				continue
			}
			if strings.TrimRight(u.Path, "/") == strings.TrimRight(base.Path, "/") && u.Query().Get("page") != "" {
				q := base.Query()
				q.Set("page", u.Query().Get("page"))
				next := *base
				next.Host = final.Host
				next.RawQuery = q.Encode()
				if raw := next.String(); !pages[raw] {
					pages[raw] = true
					queue = append(queue, raw)
				}
			}
			if !s.Detail.MatchString(u.Path) {
				continue
			}
			listRead = true
			title := compact(plain(m[2]))
			if title == "" && s.Company == "uzum" {
				if card := uzumCardRE.FindStringSubmatch(m[0]); len(card) > 1 {
					var data struct{ Title string }
					if json.Unmarshal([]byte(html.UnescapeString(card[1])), &data) == nil {
						title = compact(data.Title)
					}
				}
			}
			if !isRole(title) || s.Tech == "" && languages(title) == "" {
				continue
			}
			if raw := vacancyURL(u); !seen[raw] {
				seen[raw] = true
				links = append(links, raw)
			}
		}
	}
	if !listRead && len(warnings) == 0 {
		return nil, errors.New("mos vakansiya havolasi topilmadi")
	}
	out, failed := a.webDetails(s, links, true)
	if failed > 0 {
		warnings = append(warnings, fmt.Errorf("%d vakansiya sahifasi ochilmadi", failed))
	}
	return out, errors.Join(warnings...)
}

func (s Site) sameHost(expected, actual string) bool {
	if expected == actual {
		return true
	}
	return s.Name == "hh.uz" && (actual == "hh.uz" || strings.HasSuffix(actual, ".hh.uz"))
}

func (a *Repository) webDetails(s Site, links []string, listed bool) ([]Job, int) {
	var wg sync.WaitGroup
	pending := make(chan string)
	type result struct {
		job Job
		err error
	}
	results := make(chan result, len(links))
	for range min(HTTPPerHost, len(links)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for link := range pending {
				job, err := a.webJob(s, link, listed)
				results <- result{job, err}
			}
		}()
	}
	for _, link := range links {
		pending <- link
	}
	close(pending)
	wg.Wait()
	close(results)
	var jobs []Job
	failed := 0
	for r := range results {
		if r.err == nil {
			jobs = append(jobs, r.job)
		} else if r.err != errUnmatched && r.err != errClosed {
			failed++
		}
	}
	return jobs, failed
}

func (a *Repository) Brave(sites []Site) ([]Job, error) {
	var jobs []Job
	var warnings []error
	for _, s := range sites {
		base, _ := url.Parse(s.List)
		tech := s.Tech
		if tech == "" {
			tech = "(Golang OR PHP OR Laravel)"
		} else if tech == "Go" {
			tech = "(Golang OR Go developer)"
		}
		q := "site:" + base.Host + strings.TrimRight(base.Path, "/") + " " + tech
		r, err := a.braveSearch(url.Values{"q": {q}, "count": {"20"}})
		if err != nil {
			return jobs, errors.Join(append(warnings, err)...)
		}
		seen := map[string]bool{}
		var links []string
		for _, v := range r.Web.Results {
			p, err := url.Parse(v.URL)
			if err == nil && p.Scheme == "https" && p.Host == base.Host && s.Detail.MatchString(p.Path) {
				if link := vacancyURL(p); !seen[link] {
					seen[link] = true
					links = append(links, link)
				}
			}
		}
		found, failed := a.webDetails(s, links, false)
		jobs = append(jobs, found...)
		if failed > 0 {
			warnings = append(warnings, fmt.Errorf("%s: %d vakansiya sahifasi ochilmadi", s.Name, failed))
		}
	}
	return jobs, errors.Join(warnings...)
}

func vacancyURL(u *url.URL) string {
	canonical := *u
	canonical.RawQuery, canonical.Fragment, canonical.User = "", "", nil
	if canonical.Host == "people.uzum.com" {
		canonical.Path = strings.Replace(canonical.Path, "/career/uz/", "/career/ru/", 1)
	}
	return canonical.String()
}

func listedSalary(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if !has(line, "похожие специалисты", "средняя зарплата", "similar specialists", "average salary",
			"компенсация", "relocation budget", "referral bonus") {
			if salary := salaryRE.FindString(line); salary != "" {
				return cut(compact(salary), 180)
			}
		}
	}
	return ""
}

func postingSalary(raw json.RawMessage, desc string) string {
	var data struct {
		Currency string
		Value    struct {
			Value, MinValue, MaxValue json.Number
			UnitText                  string
		}
	}
	if json.Unmarshal(raw, &data) == nil && data.Currency != "" {
		value := data.Value.Value.String()
		minimum, maximum := data.Value.MinValue.String(), data.Value.MaxValue.String()
		switch {
		case minimum != "" && maximum != "":
			value = minimum + " – " + maximum
		case minimum != "":
			value = minimum + " dan"
		case maximum != "":
			value = maximum + " gacha"
		}
		if value != "" {
			unit := map[string]string{"HOUR": "soat", "DAY": "kun", "WEEK": "hafta", "MONTH": "oy", "YEAR": "yil"}[strings.ToUpper(data.Value.UnitText)]
			if unit != "" {
				unit = " / " + unit
			}
			return value + " " + data.Currency + unit
		}
	}
	return listedSalary(desc)
}

func contentHTML(raw string) string {
	if m := mainRE.FindStringSubmatch(raw); len(m) > 1 {
		return noiseRE.ReplaceAllString(m[1], "")
	}
	if m := articleRE.FindStringSubmatch(raw); len(m) > 1 {
		return noiseRE.ReplaceAllString(m[1], "")
	}
	return noiseRE.ReplaceAllString(raw, "")
}
