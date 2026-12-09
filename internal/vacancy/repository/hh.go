package repository

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"jobradar/internal/vacancy/model"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type HHSalary struct {
	From, To *int
	Currency string
	Gross    *bool
}
type HHItem struct {
	ID, Name                             string
	Alternate                            string `json:"alternate_url"`
	URL                                  string
	Published                            string `json:"published_at"`
	Archived                             bool
	Salary                               *HHSalary
	SalaryRange                          *HHSalary `json:"salary_range"`
	Area, Employer, Experience, Schedule struct{ ID, Name string }
	WorkFormat                           []struct{ ID, Name string } `json:"work_format"`
	Snippet                              struct{ Requirement, Responsibility string }
	Description                          string
	Contacts                             *struct {
		Name, Email string
		Phones      []struct{ Country, City, Number, Comment string }
	}
	Skills []struct{ Name string } `json:"key_skills"`
}

func money(s *HHSalary) string {
	if s == nil {
		return ""
	}
	v := ""
	if s.From != nil {
		v = fmt.Sprint(*s.From)
	}
	if s.To != nil {
		if v != "" {
			v += " – "
		} else {
			v = "gacha "
		}
		v += fmt.Sprint(*s.To)
	} else if v != "" {
		v += " dan"
	}
	if v == "" {
		return ""
	}
	v += " " + s.Currency
	if s.Gross != nil {
		if *s.Gross {
			v += " (gross)"
		} else {
			v += " (net)"
		}
	}
	return v
}
func hhFormat(h HHItem) string {
	var format string
	for _, w := range h.WorkFormat {
		switch strings.ToUpper(w.ID) {
		case "REMOTE":
			return model.Online
		case "HYBRID":
			format = model.Hybrid
		case "ON_SITE", "FIELD":
			if format == "" {
				format = model.Office
			}
		}
	}
	if format != "" {
		return format
	}
	if strings.EqualFold(h.Schedule.ID, "remote") {
		return model.Online
	}
	return workFormat(h.Schedule.Name)
}

func hhSalary(h HHItem) string {
	if salary := money(h.SalaryRange); salary != "" {
		return salary
	}
	return money(h.Salary)
}

func (a *Repository) HHDetail(j Job) (Job, error) {
	b, e := a.fetch(j.API)
	if e != nil {
		if errors.Is(e, statusError(http.StatusNotFound)) || errors.Is(e, statusError(http.StatusGone)) {
			j.Active = false
			return j, nil
		}
		return j, e
	}
	var h HHItem
	if e = json.Unmarshal(b, &h); e != nil {
		return j, e
	}
	if "hh:"+h.ID != j.ID {
		return j, errors.New("HH vakansiya ID mos kelmadi")
	}
	if h.Archived {
		j.Active = false
		j.Status = "Yopilgan"
		return j, nil
	}
	j.Description = plain(h.Description)
	if len(h.Skills) > 0 {
		ss := []string{}
		for _, s := range h.Skills {
			ss = append(ss, s.Name)
		}
		j.Description = "Stack: " + strings.Join(ss, ", ") + "\n" + j.Description
	}
	if salary := hhSalary(h); salary != "" {
		j.Salary = salary
	}
	if format := hhFormat(h); format != "" {
		j.Format = format
	}
	if h.Area.Name != "" {
		j.Location = h.Area.Name
	}
	if h.Contacts != nil {
		c := h.Contacts
		j.Contact = strings.TrimSpace(c.Name + " " + c.Email)
		for _, p := range c.Phones {
			j.Contact += " +" + p.Country + p.City + p.Number + " " + p.Comment
		}
	}
	if languages(j.Title) == "" {
		if tech := languages(j.Description); tech != "" {
			j.Lang = tech
		}
	}
	if closeRE.MatchString(j.Description) {
		j.Active = false
	}
	return j, nil
}
func (a *Repository) HH(area, lang string, employer ...string) ([]Job, error) {
	q := url.Values{"area": {area}, "per_page": {"100"}, "order_by": {"publication_time"}, "search_field": {"name", "description"}}
	if len(employer) > 0 {
		q.Set("employer_id", employer[0])
	}
	if lang == "Go" {
		q.Set("text", "Golang OR Go")
	} else {
		q.Set("text", "PHP OR Laravel OR Symfony OR Yii")
	}
	if area == "97" {
		q.Set("host", "hh.uz")
	} else {
		q.Set("host", "hh.ru")
		q.Set("work_format", "REMOTE")
	}
	if strings.TrimSpace(os.Getenv("HH_API_TOKEN")) == "" {
		return a.hhPublic(q, lang)
	}
	jobs, err := a.hhPages(q, area, lang, time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), time.Now().UTC().Add(time.Minute))
	if err == nil || len(jobs) > 0 {
		return jobs, err
	}
	public, publicErr := a.hhPublic(q, lang)
	return public, errors.Join(err, publicErr)
}

var hhPublicPath = regexp.MustCompile(`^/vacancy/[1-9][0-9]*$`)

func (a *Repository) hhPublic(q url.Values, tech string) ([]Job, error) {
	host := q.Get("host")
	country := model.Uzbekistan
	if host == "hh.ru" {
		country = model.Russia
	}
	q.Del("host")
	q.Del("per_page")
	q.Set("items_on_page", "50")
	q.Set("search_field", "name")
	base := "https://" + host + "/search/vacancy"
	jobs, err := a.Site(Site{
		Name: host, List: base + "?" + q.Encode(), Tech: tech, Detail: hhPublicPath, Country: country,
	})
	if len(jobs) > 0 && err == nil {
		return jobs, nil
	}
	q.Del("items_on_page")
	data, rssErr := a.fetch(base + "/rss?" + q.Encode())
	if rssErr != nil {
		return jobs, errors.Join(err, rssErr)
	}
	var rss struct {
		Channel *struct {
			Items []struct {
				Title       string `xml:"title"`
				Link        string `xml:"link"`
				Description string `xml:"description"`
				Published   string `xml:"pubDate"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	if rssErr = xml.Unmarshal(data, &rss); rssErr != nil {
		return jobs, errors.Join(err, rssErr)
	}
	if rss.Channel == nil {
		return jobs, errors.Join(err, errors.New("HH RSS kanali topilmadi"))
	}
	seen := map[string]bool{}
	for _, j := range jobs {
		seen[j.ID] = true
	}
	for _, item := range rss.Channel.Items {
		u, parseErr := url.Parse(item.Link)
		match := languages(item.Title)
		if parseErr != nil || u.Scheme != "https" || u.Host != host || !hhPublicPath.MatchString(u.Path) ||
			!isRole(item.Title) || !strings.Contains(match, tech) {
			continue
		}
		id := "hh:" + strings.TrimPrefix(u.Path, "/vacancy/")
		if seen[id] {
			continue
		}
		seen[id] = true
		desc := plain(item.Description)
		var company, city, format string
		for _, line := range strings.Split(desc, "\n") {
			if v, found := strings.CutPrefix(line, "Вакансия компании:"); found {
				company = strings.TrimSpace(v)
			}
			if v, found := strings.CutPrefix(line, "Регион:"); found {
				city = strings.TrimSpace(v)
			}
		}
		if country == model.Russia {
			format = model.Online
		}
		jobs = append(jobs, Job{
			ID: id, Title: item.Title, Company: company, Lang: match, Salary: listedSalary(desc), Format: format,
			Country: country, Location: city, Source: host + " RSS", URL: vacancyURL(u),
			Published: item.Published, Status: "HH ochiq RSS ro‘yxatida", Active: true,
		})
	}
	return jobs, err
}

func (s Site) hhWebJob(raw, desc string, final *url.URL, title, tech string) (Job, error) {
	var employer, city, format, salary, published string
	if m := hhEmployerRE.FindStringSubmatch(raw); len(m) > 1 {
		employer = compact(plain(m[1]))
	}
	if m := hhAddressRE.FindStringSubmatch(raw); len(m) > 1 {
		city, _, _ = strings.Cut(compact(plain(m[1])), ",")
	}
	if m := hhFormatRE.FindStringSubmatch(raw); len(m) > 1 {
		format = workFormat(plain(m[1]))
	}
	if m := hhSalaryRE.FindStringSubmatch(raw); len(m) > 1 {
		salary = listedSalary(compact(plain(m[1])))
	}
	if m := hhDateRE.FindStringSubmatch(raw); len(m) > 1 {
		published = m[1]
	}
	if format == "" {
		if s.Country == model.Russia {
			// The Russian public listing is requested with work_format=REMOTE.
			format = model.Online
		} else {
			format = workFormat(desc)
		}
	}
	if s.Country == model.Russia && format != model.Online {
		return Job{}, errUnmatched
	}
	return Job{
		ID: "hh:" + strings.TrimPrefix(final.Path, "/vacancy/"), Title: title, Company: employer, Lang: tech,
		Salary: salary, Format: format, Country: s.Country, Location: city, Source: s.Name, Published: published,
		URL: vacancyURL(final), Contact: cut(strings.Join(contactRE.FindAllString(desc, 4), ", "), 300),
		Description: desc, Status: "HH ochiq sahifasida", Active: true,
	}, nil
}

// Split oversized HH queries by publication time; no local result-count cap.
func (a *Repository) hhPages(q url.Values, area, lang string, from, to time.Time) ([]Job, error) {
	out := []Job{}
	for page := 0; ; page++ {
		q.Set("page", strconv.Itoa(page))
		b, e := a.fetch("https://api.hh.ru/vacancies?" + q.Encode())
		if e != nil {
			return out, e
		}
		var r struct {
			Items []HHItem
			Pages int
			Found int
		}
		if e = json.Unmarshal(b, &r); e != nil {
			return out, e
		}
		if r.Items == nil {
			return out, errors.New("HH items mavjud emas")
		}
		if page == 0 && (r.Found > 2000 || r.Pages > 20) {
			if to.Sub(from) <= time.Second {
				return out, fmt.Errorf("HH API: 2000+ natija bir sekundda; qamrov to‘liq emas")
			}
			mid := from.Add(to.Sub(from) / 2).Truncate(time.Second)
			if !mid.After(from) || !mid.Before(to) {
				return out, fmt.Errorf("HH API: sana oralig‘ini ajratib bo‘lmadi")
			}
			var combined []Job
			var warnings []error
			for _, span := range [][2]time.Time{{from, mid}, {mid, to}} {
				sub := url.Values{}
				for k, v := range q {
					sub[k] = append([]string(nil), v...)
				}
				sub.Set("date_from", span[0].Format(time.RFC3339))
				sub.Set("date_to", span[1].Format(time.RFC3339))
				jobs, err := a.hhPages(sub, area, lang, span[0], span[1])
				combined = append(combined, jobs...)
				if err != nil {
					warnings = append(warnings, err)
				}
			}
			return combined, errors.Join(warnings...)
		}
		for _, h := range r.Items {
			id, err := strconv.ParseUint(h.ID, 10, 64)
			if err != nil || id == 0 || !isRole(h.Name) {
				continue
			}
			desc := plain(h.Snippet.Requirement + "\n" + h.Snippet.Responsibility)
			l := languages(h.Name)
			if l == "" {
				l = languages(desc)
			}
			if !strings.Contains(l, lang) {
				continue
			}
			format := hhFormat(h)
			country, source := model.Uzbekistan, "hh.uz"
			if area == "113" {
				country, source = model.Russia, "hh.ru"
				// The search API applies REMOTE even when a list item omits work_format.
				if format == "" {
					format = model.Online
				}
			}
			if h.Archived {
				continue
			}
			out = append(out, Job{
				ID: "hh:" + h.ID, Title: h.Name, Company: h.Employer.Name, Lang: l,
				Level: level(h.Name), Salary: hhSalary(h), Format: format, Country: country, Location: h.Area.Name,
				Source: source, URL: "https://" + source + "/vacancy/" + h.ID, API: "https://api.hh.ru/vacancies/" + h.ID,
				Description: desc, Published: h.Published, Active: true, Status: "HH ro‘yxatida faol",
			})
		}
		if page+1 >= r.Pages {
			return out, nil
		}
	}
}
