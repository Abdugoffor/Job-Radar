package repository

import (
	"strings"
	"unicode"
)

type Company struct {
	ID, Name string
	Aliases  []string
}

var Companies = []Company{
	{"yandex", "Yandex", []string{"яндекс"}},
	{"uzum", "Uzum", []string{"узум"}},
	{"rwb", "Wildberries / RWB", []string{"wildberries", "вайлдберриз", "рвб"}},
	{"ozon", "Ozon", []string{"озон"}},
	{"alif", "Alif", []string{"алиф"}},
	{"epam", "EPAM", nil},
	{"exadel", "Exadel", nil},
	{"mytaxi", "MyTaxi", []string{"my taxi"}},
	{"click", "Click", []string{"клик"}},
	{"payme", "Payme", nil},
	{"tbc", "TBC", []string{"тбс"}},
	{"beeline", "Beeline", []string{"билайн"}},
	{"veon", "VEON", nil},
	{"andersen", "Andersen", nil},
	{"amocrm", "amoCRM", nil},
	{"uzinfocom", "Uzinfocom", nil},
	{"indrive", "inDrive", []string{"in drive"}},
	{"avito", "Avito", []string{"авито"}},
	{"kaspersky", "Kaspersky", []string{"касперский", "касперского"}},
	{"2gis", "2GIS", []string{"2гис"}},
	{"jetbrains", "JetBrains", nil},
	{"ucoz", "uCoz", nil},
}

func FindCompany(id string) (Company, bool) {
	for _, company := range Companies {
		if company.ID == id {
			return company, true
		}
	}
	return Company{}, false
}

func (c Company) Matches(employer string) bool {
	if c.ID == "" {
		return false
	}
	employer = companyWords(employer)
	if strings.Contains(employer, companyWords(c.ID)) {
		return true
	}
	for _, alias := range c.Aliases {
		if strings.Contains(employer, companyWords(alias)) {
			return true
		}
	}
	return false
}

func companyWords(s string) string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	return " " + strings.Join(words, " ") + " "
}

func Priority(employer string) bool {
	for _, company := range Companies {
		if company.Matches(employer) {
			return true
		}
	}
	return false
}
