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
	CobaltAPI   string `json:"cobalt_api"`
}

var Cfg Config

func LoadConfig() {
	Cfg.Token = os.Getenv("BOT_TOKEN")
	Cfg.DownloadDir = "downloads"
	Cfg.YtDlpPath = "./yt-dlp"
	Cfg.Mode = "preview"
	Cfg.CobaltAPI = ""

	f, err := os.Open("bot.json")
	if err != nil {
		return
	}
	defer f.Close()
	_ = json.NewDecoder(f).Decode(&Cfg)
}
