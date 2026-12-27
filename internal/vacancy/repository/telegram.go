package repository

import (
	"errors"
	"fmt"
	"jobradar/internal/vacancy/model"
	"strconv"
	"strings"
	"sync"
	"time"
)

const telegramRefresh = time.Minute
const telegramFullRefresh = 6 * time.Hour

type telegramHistory struct {
	mu                sync.Mutex
	newest            int
	fullAt, checkedAt time.Time
	jobs              map[int]Job
	lastJobs          []Job
	lastErr           error
}

type telegramScan struct {
	jobs           map[int]Job
	newest, oldest int
	full           bool
}

func (a *Repository) Telegram(channel string) ([]Job, error) {
	days, err := strconv.Atoi(env("TG_LOOKBACK_DAYS", "60"))
	if err != nil || days < 0 {
		return nil, errors.New("TG_LOOKBACK_DAYS noto‘g‘ri")
	}
	key := struct {
		channel string
		days    int
	}{strings.ToLower(channel), days}
	entry, _ := a.telegram.LoadOrStore(key, &telegramHistory{})
	history := entry.(*telegramHistory)
	history.mu.Lock()
	defer history.mu.Unlock()
	if time.Since(history.checkedAt) < telegramRefresh {
		return history.lastJobs, history.lastErr
	}
	var cutoff time.Time
	if days > 0 {
		cutoff = time.Now().AddDate(0, 0, -days)
	}
	stopAt := history.newest
	if time.Since(history.fullAt) >= telegramFullRefresh {
		stopAt = 0
	}
	scan, err := a.telegramPages(channel, stopAt, cutoff)
	if !scan.full || err != nil {
		for id, job := range history.jobs {
			// A successful page replaces the overlapping portion, including deleted posts.
			if (err == nil && id >= scan.oldest) || scan.jobs[id].ID != "" {
				continue
			}
			published, _ := time.Parse(time.RFC3339, job.Published)
			if !published.Before(cutoff) {
				scan.jobs[id] = job
			}
		}
	}
	var jobs []Job
	for _, job := range scan.jobs {
		jobs = append(jobs, job)
	}
	history.lastJobs, history.lastErr, history.checkedAt = jobs, err, time.Now()
	if err == nil {
		history.jobs, history.newest = scan.jobs, scan.newest
		if scan.full {
			history.fullAt = history.checkedAt
		}
	}
	return jobs, err
}

func (a *Repository) telegramPages(channel string, stopAt int, cutoff time.Time) (telegramScan, error) {
	raw := "https://t.me/s/" + channel
	out := telegramScan{jobs: map[int]Job{}}
	before := 0
	for {
		address := raw
		if before > 0 {
			address += "?before=" + strconv.Itoa(before)
		}
		b, e := a.fetch(address)
		if e != nil {
			return out, e
		}
		s := string(b)
		ms := tgBlock.FindAllStringSubmatchIndex(s, -1)
		if len(ms) == 0 {
			if before == 0 {
				return out, errors.New("public post topilmadi / HTML o‘zgargan")
			}
			out.full = true
			return out, nil
		}
		oldest := 0
		reached := false
		for i, m := range ms {
			post := s[m[2]:m[3]]
			parts := strings.Split(post, "/")
			if len(parts) != 2 || !strings.EqualFold(parts[0], channel) {
				continue
			}
			id, err := strconv.Atoi(parts[1])
			if err != nil || id <= 0 {
				continue
			}
			if oldest == 0 || id < oldest {
				oldest = id
			}
			if id > out.newest {
				out.newest = id
			}
			end := len(s)
			if i+1 < len(ms) {
				end = ms[i+1][0]
			}
			block := s[m[1]:end]
			tm := tgTime.FindStringSubmatch(block)
			if len(tm) < 2 {
				continue
			}
			t, e := time.Parse(time.RFC3339, tm[1])
			if e != nil {
				continue
			}
			if t.Before(cutoff) {
				reached = true
				continue
			}
			start := strings.Index(block, "tgme_widget_message_text")
			if start < 0 {
				continue
			}
			block = block[start:]
			if p := strings.Index(block, ">"); p >= 0 {
				block = block[p+1:]
			}
			if p := strings.Index(block, "tgme_widget_message_footer"); p >= 0 {
				block = block[:p]
			}
			desc := plain(block)
			l := languages(desc)
			if l == "" || !isRole(desc) || closeRE.MatchString(desc) || has(desc, "ищу работу", "ищу стажировку", "looking for a job", "резюме кандидата") {
				continue
			}
			if !telegramHiring(desc) {
				continue
			}
			country, city := telegramLocation(desc)
			format := workFormat(desc)
			if country == "" || country == model.Russia && format != model.Online {
				continue
			}
			title := ""
			for _, line := range strings.Split(desc, "\n") {
				tagsOnly := true
				for _, word := range strings.Fields(line) {
					if !strings.HasPrefix(word, "#") {
						tagsOnly = false
						break
					}
				}
				if !tagsOnly {
					title = cut(compact(line), 110)
					break
				}
			}
			if title == "" {
				title = l + " developer"
			}
			out.jobs[id] = Job{
				ID: "tg:" + key(strings.ToLower(post)), Title: title, Company: companyFromPost(desc), Lang: l, Level: level(desc),
				Salary: listedSalary(desc), Format: format, Country: country, Location: city, Source: "Telegram @" + channel,
				URL: "https://t.me/" + post, Contact: cut(strings.Join(contactRE.FindAllString(desc, 6), ", "), 300),
				Description: desc, Published: tm[1], Status: "Post ochiq, vakansiya faolligi tasdiqlanmagan", Active: true,
			}
		}
		if oldest > 0 && (out.oldest == 0 || oldest < out.oldest) {
			out.oldest = oldest
		}
		if reached || oldest == 1 {
			out.full = true
			return out, nil
		}
		if oldest == 0 || (before > 0 && oldest >= before) {
			return out, fmt.Errorf("Telegram tarix sahifalashi to‘xtadi; qamrov qisman")
		}
		if stopAt > 0 && oldest <= stopAt {
			return out, nil
		}
		before = oldest
		time.Sleep(350 * time.Millisecond)
	}
}

func telegramLocation(desc string) (model.Country, string) {
	for _, line := range strings.Split(desc, "\n") {
		if has(line, "локация", "город:", "location", "joylashuv", "manzil", "shahar") {
			if country, city := jobLocation(line); country != "" || otherCountry(line) {
				return country, city
			}
		}
	}
	return jobLocation(desc)
}

func companyFromPost(desc string) string {
	for _, line := range strings.Split(desc, "\n") {
		lower := strings.ToLower(strings.TrimSpace(line))
		for _, prefix := range []string{"компания:", "company:", "kompaniya:", "работодатель:"} {
			if strings.HasPrefix(lower, prefix) {
				return cut(strings.TrimSpace(line[len(prefix):]), 150)
			}
		}
	}
	return ""
}

func telegramHiring(desc string) bool {
	if has(desc, "ish izlamoqda", "ish izlayman", "ish qidiryapman", "ish qidirmoqda", "ish joyi kerak") {
		return false
	}
	return has(desc, "ваканси", "vacancy", "hiring", "ищем", "требуется", "ищет", "vakansiya", "#job", "#работа", "на работу",
		"izlamoqda", "izlaymiz", "izlanmoqda", "qidirilmoqda", "qidiramiz", "qidirmoqda", "qidiryapmiz",
		"ishga taklif", "ishga qabul qilamiz", "dasturchi kerak", "developer kerak", "jamoamizga qo‘shiling", "jamoamizga qo'shiling") ||
		has(desc, "talablar") && has(desc, "majburiyatlar", "vazifalar", "maosh") ||
		has(desc, "maosh") && has(desc, "ish vaqti", "tajriba")
}
