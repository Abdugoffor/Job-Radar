package repository

import (
	"jobradar/internal/vacancy/model"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const LinkedInSource = "LinkedIn Jobs"

var linkedInPath = regexp.MustCompile(`^/jobs/view/(?:[^/]+-)?([0-9]+)/?$`)

func (a *Repository) LinkedIn(country model.Country, tech string, company Company) ([]Job, error) {
	location := "(Uzbekistan OR Tashkent OR Узбекистан OR Ташкент)"
	if country == model.Russia {
		location = "(Russia OR Россия OR Москва) (remote OR удаленно OR удалённо)"
	}
	query := url.Values{
		"q":     {"site:linkedin.com/jobs/view/ " + linkedInKeywords(tech, company) + " " + location},
		"count": {"20"}, "freshness": {"pm"}, "text_decorations": {"false"},
	}
	var jobs []Job
	seen := map[string]bool{}
	// Brave accepts offsets 0–9. Stop if the index repeats a page.
	for page := 0; page <= 9; page++ {
		query.Set("offset", strconv.Itoa(page))
		response, err := a.braveSearch(query)
		if err != nil {
			return jobs, err
		}
		newLinks := false
		for _, entry := range response.Web.Results {
			u, id := linkedInVacancy(entry.URL)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			newLinks = true
			if job, ok := linkedInJob(entry, u, id, country, tech); ok {
				jobs = append(jobs, job)
			}
		}
		if !response.Query.More || !newLinks {
			break
		}
	}
	return jobs, nil
}

func linkedInKeywords(tech string, company Company) string {
	words := "(Golang OR \"Go developer\" OR PHP OR Laravel)"
	if tech == "Go" {
		words = "(Golang OR \"Go developer\" OR \"Go разработчик\")"
	} else if tech == "PHP" {
		words = "(PHP OR Laravel OR Symfony)"
	}
	if company.Name != "" {
		names := []string{strconv.Quote(company.Name)}
		for _, alias := range company.Aliases {
			names = append(names, strconv.Quote(alias))
		}
		if strings.Contains(company.Name, "/") {
			for _, name := range strings.Split(company.Name, "/") {
				names = append(names, strconv.Quote(strings.TrimSpace(name)))
			}
		}
		words += " (" + strings.Join(names, " OR ") + ")"
	}
	return words
}

func LinkedInSearchURL(country model.Country, tech string, company Company) string {
	params := url.Values{"keywords": {linkedInKeywords(tech, company)}, "location": {"Uzbekistan"}}
	if country == model.Russia {
		params.Set("location", "Russia")
		params.Set("f_WT", "2")
	}
	return "https://www.linkedin.com/jobs/search/?" + params.Encode()
}

func linkedInVacancy(raw string) (*url.URL, string) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return nil, ""
	}
	host := strings.ToLower(u.Hostname())
	if host != "linkedin.com" && !strings.HasSuffix(host, ".linkedin.com") {
		return nil, ""
	}
	m := linkedInPath.FindStringSubmatch(u.Path)
	if len(m) == 0 {
		return nil, ""
	}
	return u, m[1]
}

func linkedInJob(entry braveResult, u *url.URL, id string, country model.Country, tech string) (Job, bool) {
	heading, _, _ := strings.Cut(compact(plain(entry.Title)), " | LinkedIn")
	title, employer, location := linkedInHeading(heading)
	desc := plain(entry.Description)
	if !isRole(title) || closeRE.MatchString(heading+"\n"+desc) ||
		has(desc, "no longer accepting applications", "no longer available", "position has been filled") {
		return Job{}, false
	}
	language := languages(title)
	if language == "" {
		language = languages(desc)
	}
	if language == "" || tech != "" && !strings.Contains(language, tech) {
		return Job{}, false
	}
	detected, city := jobLocation(location)
	if detected == "" && location == "" {
		detected, city = jobLocation(desc)
	}
	format := workFormat(location)
	if format == "" {
		format = workFormat(desc)
	}
	if detected != country || country == model.Russia && format != model.Online {
		return Job{}, false
	}
	return Job{
		ID: "linkedin:" + id, Title: title, Company: employer, Lang: language,
		Country: country, Location: city, Format: format, Salary: listedSalary(desc),
		Source: LinkedInSource, URL: vacancyURL(u), Contact: strings.TrimSpace(contactRE.FindString(desc)),
		Status: "Qidiruv indeksi; faolligi tasdiqlanmagan", Active: true,
	}, true
}

func linkedInHeading(heading string) (title, company, location string) {
	if employer, hiring, ok := strings.Cut(heading, " hiring "); ok {
		company = employer
		if i := strings.LastIndex(hiring, " in "); i >= 0 {
			return hiring[:i], company, hiring[i+len(" in "):]
		}
		return hiring, company, ""
	}
	role, location, _ := strings.Cut(heading, " — ")
	if i := strings.LastIndex(role, " at "); i >= 0 {
		return role[:i], role[i+len(" at "):], location
	}
	return role, "", location
}
