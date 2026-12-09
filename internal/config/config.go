package config

import (
	"os"
)

type Config struct {
	Token, Owner, UserAgent string
}

func Load() Config {
	ua := os.Getenv("HTTP_USER_AGENT")
	if ua == "" {
		ua = "JobRadar/2.0 (set your contact email)"
	}
	return Config{os.Getenv("BOT_TOKEN"), os.Getenv("OWNER_CHAT_ID"), ua}
}
