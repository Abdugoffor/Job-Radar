package main

import (
	"log"
	"time"
	_ "time/tzdata"

	"jobradar/internal/config"
	"jobradar/internal/telegram"
	"jobradar/internal/vacancy/handler"
	"jobradar/internal/vacancy/repository"
	"jobradar/internal/vacancy/service"
)

func main() {
	cfg := config.Load()
	if cfg.Token == "" {
		log.Fatal("BOT_TOKEN is required")
	}

	location, err := time.LoadLocation("Asia/Tashkent")
	if err != nil {
		log.Fatal(err)
	}

	bot := telegram.New(cfg.Token)
	repo := repository.New(cfg.UserAgent)
	h := handler.New(bot, service.New(repo), cfg.Owner)

	if cfg.Owner != "" {
		go runReports(location, h.Report)
	}
	h.Run()
}

func runReports(location *time.Location, report func()) {
	for {
		now := time.Now().In(location)
		year, month, day := now.Date()
		next := time.Date(year, month, day+1, 8, 0, 0, 0, location)
		for _, hour := range []int{8, 13, 20} {
			slot := time.Date(year, month, day, hour, 0, 0, 0, location)
			if slot.After(now) {
				next = slot
				break
			}
		}
		time.Sleep(time.Until(next))
		report()
	}
}
