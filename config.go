package main

import (
	"encoding/json"
	"os"
)

type Config struct {
	Token       string `json:"token"`
	DownloadDir string `json:"download_dir"`
	YtDlpPath   string `json:"yt_dlp_path"`
	Mode        string `json:"mode"`
}

var Cfg = Config{
	Token:       "1234567890:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
	DownloadDir: "downloads",
	YtDlpPath:   "./yt-dlp",
	Mode:        "preview",
}

func LoadConfig() {
	b, err := os.ReadFile("bot.json")
	if err != nil {
		return
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return
	}
	if c.Token != "" {
		Cfg.Token = c.Token
	}
	if c.DownloadDir != "" {
		Cfg.DownloadDir = c.DownloadDir
	}
	if c.YtDlpPath != "" {
		Cfg.YtDlpPath = c.YtDlpPath
	}
	if c.Mode != "" {
		switch c.Mode {
		case "preview", "file", "both":
			Cfg.Mode = c.Mode
		}
	}
}
