package service

import (
	"strings"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
)

func certificateFromReport(block map[string]string, enabled bool) *model.SSLInfo {
	value := func(key string) *string {
		text := strings.TrimSpace(block[key])
		if text == "" || text == "-" {
			return nil
		}
		return &text
	}
	date := func(key string) *string {
		if text := value(key); text != nil {
			for _, layout := range []string{time.RFC3339, "Jan _2 15:04:05 2006 MST"} {
				if parsed, err := time.Parse(layout, *text); err == nil {
					formatted := parsed.UTC().Format(time.RFC3339)
					return &formatted
				}
			}
		}
		return nil
	}
	hostnames := dokku.ParseWords(block["ssl hostnames"])
	if hostnames == nil {
		hostnames = []string{}
	}
	return &model.SSLInfo{Enabled: enabled, Hostnames: hostnames, Issuer: value("ssl issuer"), Subject: value("ssl subject"), Verified: value("ssl verified"), StartsAt: date("ssl starts at"), ExpiresAt: date("ssl expires at")}
}
