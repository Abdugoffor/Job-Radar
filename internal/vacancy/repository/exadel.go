package repository

import (
	"encoding/json"
	"jobradar/internal/vacancy/model"
	"strings"
)

// Exadel's public Greenhouse job board; no account or DB.
func (a *Repository) Exadel() ([]Job, error) {
	b, e := a.fetch("https://boards-api.greenhouse.io/v1/boards/exadelinc/jobs?content=true")
	if e != nil {
		return nil, e
	}
	var r struct {
		Jobs []struct {
			ID             int64
			Title, Content string
			URL            string `json:"absolute_url"`
			Location       struct{ Name string }
			Updated        string `json:"updated_at"`
		}
	}
	if e = json.Unmarshal(b, &r); e != nil {
		return nil, e
	}
	out := []Job{}
	for _, v := range r.Jobs {
		if v.ID <= 0 || !publicJobURL(v.URL) || !isRole(v.Title) {
			continue
		}
		d := plain(v.Content)
		l := languages(v.Title)
		if l == "" {
			l = languages(d)
		}
		country, _ := jobLocation(v.Location.Name)
		format := workFormat(v.Location.Name + "\n" + d)
		if l == "" || country == "" || country == model.Russia && format != model.Online || closeRE.MatchString(d) {
			continue
		}
		out = append(out, Job{
			ID: "exadel:" + key(v.URL), Title: v.Title, Company: "Exadel", Lang: l, Level: level(v.Title),
			Description: d, Salary: listedSalary(d), Format: format, Country: country, Location: v.Location.Name,
			Source: "Exadel / Greenhouse", URL: v.URL, Contact: cut(strings.Join(contactRE.FindAllString(d, 4), ", "), 300),
			Published: v.Updated, Status: "Rasmiy ro‘yxatda faol", Active: true,
		})
	}
	return out, nil
}
