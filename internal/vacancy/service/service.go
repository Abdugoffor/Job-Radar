package service

import (
	"fmt"
	"jobradar/internal/vacancy/model"
	"jobradar/internal/vacancy/repository"
	"sort"
	"strings"
	"sync"
	"time"
)

type Service struct {
	repo    *repository.Repository
	cacheMu sync.Mutex
	sources map[string]*sourceResult
}

type Filter struct {
	Tech    string
	Country model.Country
	Company string
}

func (f Filter) Technologies() []string {
	if f.Tech != "" {
		return []string{f.Tech}
	}
	return []string{"Go", "PHP"}
}

func New(repo *repository.Repository) *Service {
	return &Service{repo: repo, sources: make(map[string]*sourceResult)}
}

type sourceResult struct {
	done    chan struct{}
	jobs    []model.Job
	err     error
	expires time.Time
}

// Source results can be reused across country, technology and company filters.
func (s *Service) sourceJobs(key string, run func() ([]model.Job, error)) ([]model.Job, error) {
	if key == "" {
		return run()
	}
	s.cacheMu.Lock()
	now := time.Now()
	for k, cached := range s.sources {
		if !cached.expires.IsZero() && !cached.expires.After(now) {
			delete(s.sources, k)
		}
	}
	if cached := s.sources[key]; cached != nil {
		s.cacheMu.Unlock()
		<-cached.done
		return cached.jobs, cached.err
	}
	entry := &sourceResult{done: make(chan struct{})}
	s.sources[key] = entry
	s.cacheMu.Unlock()

	jobs, err := run()
	ttl := 2 * time.Minute
	if err != nil {
		ttl = 20 * time.Second
	}
	s.cacheMu.Lock()
	entry.jobs, entry.err, entry.expires = jobs, err, time.Now().Add(ttl)
	close(entry.done)
	s.cacheMu.Unlock()
	return jobs, err
}

func (s *Service) Search(filter Filter) model.Result {
	r := s.repo
	company, _ := repository.FindCompany(filter.Company)
	var result model.Result
	type task struct {
		name string
		site string
		key  string
		run  func() ([]model.Job, error)
	}
	var tasks []task
	for _, tech := range filter.Technologies() {
		if filter.Country != model.Russia {
			tasks = append(tasks, task{"hh.uz " + tech, "hh.uz", "hh.uz:" + tech, func() ([]model.Job, error) { return r.HH("97", tech) }})
			if filter.Company == "" || filter.Company == "alif" {
				tasks = append(tasks, task{"Alif / hh.uz " + tech, "hh.uz", "hh.uz:alif:" + tech, func() ([]model.Job, error) { return r.HH("97", tech, "4066963") }})
			}
		}
		if filter.Country != model.Uzbekistan {
			tasks = append(tasks, task{"hh.ru " + tech, "hh.ru", "hh.ru:" + tech, func() ([]model.Job, error) { return r.HH("113", tech) }})
		}
		if repository.BraveEnabled() {
			for _, country := range []model.Country{model.Uzbekistan, model.Russia} {
				if filter.Country == "" || country == filter.Country {
					name := repository.LinkedInSource + " " + country.Label() + " " + tech
					result.LinkedInQueries = append(result.LinkedInQueries, repository.LinkedInQuery(country, tech, company))
					tasks = append(tasks, task{name, repository.LinkedInSource, name + ":" + company.ID, func() ([]model.Job, error) {
						return r.LinkedIn(country, tech, company)
					}})
				}
			}
		}
	}
	var sites []repository.Site
	for _, site := range repository.Sites {
		if filter.Tech != "" && site.Tech != "" && site.Tech != filter.Tech ||
			filter.Country != "" && site.Country != "" && site.Country != filter.Country ||
			filter.Company != "" && site.Company != "" && site.Company != filter.Company {
			continue
		}
		if filter.Country == model.Russia && site.Name == "Habr Career" {
			site.List += "&remote=true"
		}
		sites = append(sites, site)
		tasks = append(tasks, task{site.Name, site.Name, site.List, func() ([]model.Job, error) { return r.Site(site) }})
	}
	for _, channel := range repository.Channels() {
		tasks = append(tasks, task{"Telegram @" + channel, "", "", func() ([]model.Job, error) { return r.Telegram(channel) }})
	}
	if filter.Company == "" || filter.Company == "exadel" {
		tasks = append(tasks, task{"Exadel / Greenhouse", "Exadel / Greenhouse", "exadel", r.Exadel})
	}
	if repository.BraveEnabled() {
		addresses := make([]string, 0, len(sites))
		for _, site := range sites {
			addresses = append(addresses, site.List)
		}
		tasks = append(tasks, task{"Brave Search", "", "brave:" + strings.Join(addresses, "\n"), func() ([]model.Job, error) { return r.Brave(sites) }})
	}

	type batch struct {
		jobs    []model.Job
		warning string
		site    string
	}
	out := make(chan batch, len(tasks))
	for _, t := range tasks {
		go func() {
			jobs, err := s.sourceJobs(t.key, t.run)
			var warning string
			if err != nil {
				warning = t.name + ": " + err.Error()
			}
			var checked string
			if err == nil || len(jobs) > 0 {
				checked = t.site
			}
			out <- batch{jobs, warning, checked}
		}()
	}
	unique := map[string]model.Job{}
	seenHH := map[string]bool{}
	checkedSites := map[string]bool{}
	for _, t := range tasks {
		if t.site != "" {
			checkedSites[t.site] = false
		}
	}
	pendingHH := make(chan model.Job, 100)
	details := s.enrichHH(pendingHH)
	for range tasks {
		b := <-out
		if b.site != "" {
			checkedSites[b.site] = true
		}
		if b.warning != "" {
			result.Warnings = append(result.Warnings, b.warning)
		}
		for _, j := range b.jobs {
			if _, planned := checkedSites[j.Source]; planned {
				checkedSites[j.Source] = true
			}
			if !matches(j, filter, company) {
				continue
			}
			if j.API != "" {
				if !seenHH[j.ID] {
					seenHH[j.ID] = true
					pendingHH <- j
				}
				continue
			}
			old, exists := unique[j.ID]
			if !exists || Rank(j) < Rank(old) || Rank(j) == Rank(old) && len(j.Description) > len(old.Description) {
				j.Description = trimDescription(j.Description)
				unique[j.ID] = j
			}
		}
	}
	close(pendingHH)
	for _, j := range unique {
		result.Jobs = append(result.Jobs, j)
	}
	failed := 0
	for range repository.HTTPPerHost {
		b := <-details
		for _, j := range b {
			if Rank(j) == 1 {
				failed++
			}
			if !matches(j, filter, company) {
				continue
			}
			result.Jobs = append(result.Jobs, j)
		}
	}
	if failed > 0 {
		result.Warnings = append(result.Warnings, fmt.Sprintf("HH: %d vakansiya tafsiloti ochilmadi", failed))
	}
	for _, checked := range checkedSites {
		if checked {
			result.SitesChecked++
		}
	}
	sort.Slice(result.Jobs, func(i, j int) bool {
		a, b := result.Jobs[i], result.Jobs[j]
		if Rank(a) != Rank(b) {
			return Rank(a) < Rank(b)
		}
		if a.Published != b.Published {
			return a.Published > b.Published
		}
		return a.ID < b.ID
	})
	sort.Strings(result.Warnings)
	result.At = time.Now()
	return result
}

func matches(j model.Job, filter Filter, company repository.Company) bool {
	return j.Active && j.URL != "" && (j.Country == model.Uzbekistan || j.Country == model.Russia && j.Format == model.Online) &&
		(filter.Country == "" || j.Country == filter.Country) &&
		(filter.Tech == "" || strings.Contains(j.Lang, filter.Tech)) &&
		(filter.Company == "" || company.Matches(j.Company))
}

func (s *Service) enrichHH(pending <-chan model.Job) <-chan []model.Job {
	results := make(chan []model.Job, repository.HTTPPerHost)
	for range repository.HTTPPerHost {
		go func() {
			var jobs []model.Job
			for candidate := range pending {
				j, err := s.repo.HHDetail(candidate)
				if err != nil {
					j.Status = "hh ro‘yxatida, tafsilot ochilmadi"
				}
				j.Description = trimDescription(j.Description)
				jobs = append(jobs, j)
			}
			results <- jobs
		}()
	}
	return results
}

func Rank(j model.Job) int {
	if strings.HasPrefix(j.Source, "Telegram") || strings.Contains(j.Status, "tasdiqlanmagan") {
		return 2
	}
	if strings.Contains(j.Status, "ochilmadi") {
		return 1
	}
	return 0
}

func trimDescription(s string) string {
	const limit = 3000
	n := 0
	for i := range s {
		if n == limit {
			return s[:i] + "…"
		}
		n++
	}
	return s
}
