package repository

import (
	"crypto/sha256"
	"fmt"
	"html"
	"jobradar/internal/vacancy/model"
	"net/url"
	"os"
	"regexp"
	"strings"
)

var goRE = regexp.MustCompile(`(?i)(\bgolang\b|\bgo\b|#golang|#go\b)`)
var phpRE = regexp.MustCompile(`(?i)(\bphp\b|\blaravel\b|\bsymfony\b|\byii2?\b)`)
var tags = regexp.MustCompile(`(?s)<[^>]*>`)
var breakRE = regexp.MustCompile(`(?i)<(?:br\s*/?|/p|/div|/li|/h[1-6])\s*>`)
var spaces = regexp.MustCompile(`[\t\r\n \x{00A0}\x{202F}]+`)
var salaryRE = regexp.MustCompile(`(?i)(?:(?:от|до|dan|gacha)\s+)?(?:[$€₽]\s*[0-9][0-9 ,. ]{2,}|[0-9][0-9 ,. ]{2,}(?:\s*[–—-]\s*[0-9][0-9 ,. ]{2,})?\s*(?:usd|rub|uzs|eur|сум|руб|₽|\$|€|so['’‘ʻ]m))`)
var contactRE = regexp.MustCompile(`(?i)(?:[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}|(?:^|\s)@[a-z0-9_]{5,}|\+998[0-9 ()-]{9,18}|\+7[0-9 ()-]{10,18})`)
var anchorRE = regexp.MustCompile(`(?is)<a\b[^>]*href\s*=\s*["']([^"']+)["'][^>]*>(.*?)</a\s*>`)
var tgBlock = regexp.MustCompile(`(?is)data-post=["']([^"']+)["']`)
var tgTime = regexp.MustCompile(`(?i)datetime=["']([^"']+)["']`)
var h1RE = regexp.MustCompile(`(?is)<h1\b[^>]*>(.*?)</h1>`)
var closeRE = regexp.MustCompile(`(?i)(вакансия (?:закрыта|в архиве|архивирована|неактуальна)|vacancy (?:is closed|has been closed)|вакансия больше не актуальна|this job is no longer (?:available|accepting applications))`)
var remoteRE = regexp.MustCompile(`(?i)(?:\bremote\b|удал[её]н|masofaviy|масофавий|дистанцион|worldwide|anywhere|из любой точки)`)
var russiaRE = regexp.MustCompile(`(?i)(?:\brussia\b|росси|(?:^|[^\p{L}])рф(?:$|[^\p{L}]))`)
var stackRoleRE = regexp.MustCompile(`(?i)(?:\b(?:golang|php|laravel|symfony|yii2?)\b|\b(?:senior|junior|middle|lead)\s+go\b|\bgo[ -]+(?:senior|junior|middle|lead|стаж[её]р|intern))`)

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func has(s string, xs ...string) bool {
	s = strings.ToLower(s)
	for _, x := range xs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}
func plain(s string) string {
	s = breakRE.ReplaceAllString(s, "\n")
	s = html.UnescapeString(tags.ReplaceAllString(s, " "))
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(spaces.ReplaceAllString(lines[i], " "))
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
func compact(s string) string { return strings.TrimSpace(spaces.ReplaceAllString(s, " ")) }
func cut(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
func languages(s string) string {
	g, p := goRE.MatchString(s), phpRE.MatchString(s)
	if g && p {
		return "Go+PHP"
	}
	if g {
		return "Go"
	}
	if p {
		return "PHP"
	}
	return ""
}
func isRole(s string) bool {
	if has(s, "qa engineer", "тестировщик", "финансовый аналитик", "recruiter", "devops", "sre инженер") {
		return false
	}
	return has(s, "developer", "engineer", "инженер", "разработ", "программист", "backend", "back-end", "бэкенд",
		"tech lead", "team lead", "teamlead", "тимлид", "техлид", "руководитель группы разработки", "dasturchi") ||
		stackRoleRE.MatchString(s) && has(s, "стажер", "стажёр", "intern", "junior", "senior", "middle")
}
func level(s string) string {
	switch {
	case has(s, "team lead", "teamlead", "tech lead", "тимлид", "техлид", "руководитель группы", "руководитель команды"):
		return "Team Lead"
	case has(s, "senior", "старший", "ведущий"):
		return "Senior"
	case has(s, "middle+", "мидл+"):
		return "Middle+"
	case has(s, "middle", "мидл"):
		return "Middle"
	case has(s, "junior", "джун", "стаж", "intern"):
		return "Junior / Intern"
	}
	return "Ko‘rsatilmagan"
}
func remote(s string) bool {
	return remoteRE.MatchString(s)
}

func workFormat(s string) string {
	switch {
	case has(s, "hybrid", "гибрид", "gibrid", "office and remote", "офис и удал", "офис + удал"):
		return model.Hybrid
	case has(s, "без удал", "не удал", "no remote", "not remote", "remote is not"):
		return model.Office
	case remote(s) || has(s, "онлайн-работ", "работа онлайн", "формат: онлайн", "формат работы: онлайн", "onlayn ish"):
		return model.Online
	case has(s, "office", "on-site", "onsite", "офис", "на месте", "офлайн", "ofis", "oflayn", "ish joyida"):
		return model.Office
	}
	return ""
}

var jobCities = []struct {
	country model.Country
	label   string
	names   []string
}{
	{model.Uzbekistan, "Toshkent", []string{"toshkent", "tashkent", "ташкент"}},
	{model.Uzbekistan, "Samarqand", []string{"samarqand", "samarkand", "самарканд"}},
	{model.Uzbekistan, "Buxoro", []string{"buxoro", "bukhara", "бухара"}},
	{model.Uzbekistan, "Namangan", []string{"namangan", "наманган"}},
	{model.Uzbekistan, "Andijon", []string{"andijon", "andijan", "андижан"}},
	{model.Uzbekistan, "Farg‘ona", []string{"farg‘ona", "fergana", "ферган"}},
	{model.Uzbekistan, "Nukus", []string{"nukus", "нукус"}},
	{model.Uzbekistan, "Navoiy", []string{"navoiy", "navoi", "навои"}},
	{model.Russia, "Moskva", []string{"moscow", "москв", "мск"}},
	{model.Russia, "Sankt-Peterburg", []string{"saint petersburg", "st. petersburg", "петербург"}},
	{model.Russia, "Qozon", []string{"kazan", "казан"}},
	{model.Russia, "Yekaterinburg", []string{"yekaterinburg", "екатеринбург"}},
	{model.Russia, "Novosibirsk", []string{"novosibirsk", "новосибирск"}},
	{model.Russia, "Nijniy Novgorod", []string{"nizhny novgorod", "нижний новгород"}},
	{model.Russia, "Krasnodar", []string{"krasnodar", "краснодар"}},
	{model.Russia, "Samara", []string{"samara", "самара", "самаре", "самару"}},
}

func jobLocation(s string) (model.Country, string) {
	return jobLocationIn(s, "")
}

func jobLocationIn(s string, preferred model.Country) (model.Country, string) {
	for _, city := range jobCities {
		if (preferred == "" || preferred == city.country) && has(s, city.names...) {
			return city.country, city.label
		}
	}
	switch {
	case (preferred == "" || preferred == model.Uzbekistan) && has(s, "uzbekistan", "узбекистан", "o‘zbekiston", "o'zbekiston", "oʻzbekiston"):
		return model.Uzbekistan, ""
	case (preferred == "" || preferred == model.Russia) && russiaRE.MatchString(s):
		return model.Russia, ""
	}
	return "", ""
}

func otherCountry(s string) bool {
	return has(s, "kazakhstan", "казахстан", "беларус", "belarus", "польш", "poland",
		"georgia", "грузи", "armenia", "армени", "кыргыз", "kyrgyz", "германи", "germany",
		"алматы", "almaty", "минск", "minsk", "тбилиси", "tbilisi", "кипр", "cyprus",
		"серби", "serbia", "дубай", "dubai", "украин", "ukraine", "молдов", "moldova")
}

func publicJobURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.Path != "" && u.Path != "/"
}
func key(s string) string { h := sha256.Sum256([]byte(s)); return fmt.Sprintf("%x", h[:10]) }
func resolve(base, href string) string {
	b, e := url.Parse(base)
	if e != nil {
		return ""
	}
	u, e := url.Parse(html.UnescapeString(href))
	if e != nil {
		return ""
	}
	u = b.ResolveReference(u)
	if u.Scheme != "https" || u.Host == "" {
		return ""
	}
	u.Fragment = ""
	return u.String()
}
