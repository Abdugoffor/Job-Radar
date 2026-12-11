package model

import "time"

type Job struct {
	ID, Title, Company, Lang, Level, Salary, Format, Source, URL, API, Contact, Description, Published, Status string
	Country                                                                                                    Country
	Location                                                                                                   string
	Active                                                                                                     bool
}

type Country string

const (
	Uzbekistan Country = "uz"
	Russia     Country = "ru"

	Online = "Onlayn"
	Office = "Oflayn"
	Hybrid = "Gibrid"
)

func (c Country) Label() string {
	switch c {
	case Uzbekistan:
		return "O‘zbekiston"
	case Russia:
		return "Rossiya"
	default:
		return ""
	}
}

type Result struct {
	Title           string
	Jobs            []Job
	SitesChecked    int
	LinkedInQueries []string
	Warnings        []string
	At              time.Time
}
