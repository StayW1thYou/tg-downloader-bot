# Telegram Downloader Bot

A Telegram bot that automatically downloads videos, images, and other content from links, optionally sends previews, and sends the original file. Built with **Go** and uses **yt-dlp** under the hood. No third-party Telegram libraries are required.

---

## Features

- Accepts messages containing URLs starting with `http`.
- Replies immediately with `Processing...` to indicate action.
- Downloads the content using **yt-dlp** while preserving the original filename.
- Sends previews (image/video) if supported.
- Sends original files with retries (up to 3 attempts) if needed.
- Supports flexible send modes:
  - `preview`: send only preview (default)
  - `file`: send only original file
  - `both`: send preview first, then original file
- Cleans up temporary downloaded files after sending.
- Handles large files carefully to avoid memory issues.
- Fully based on Go standard library and official Telegram Bot API.

---

## Requirements

- Go 1.20+  
- `yt-dlp` (make sure it’s executable)  
- Telegram Bot Token  

---

## Installation

1. Clone the repository:

```bash
git clone https://github.com/StayW1thYou/tg-downloader-bot.git
cd tg-downloader-bot
```

2. Build the bot:

```bash
go build -o tg-bot .
```

3. Create a configuration file `bot.json`:

```json
{
  "token": "YOUR_BOT_TOKEN",
  "download_dir": "downloads",
  "yt_dlp_path": "./yt-dlp",
  "mode": "preview"
}
```

* `token`: Your Telegram Bot token.
* `download_dir`: Where downloads are stored temporarily.
* `yt_dlp_path`: Path to `yt-dlp` executable.
* `mode`: `"preview"`, `"file"`, or `"both"`.

---

## Usage

Run the bot:

```bash
./tg-bot
```

Send a message containing an HTTP link to your bot. The bot will:

1. Reply with `Processing...`
2. Download the content
3. Send preview and/or original file according to the configured mode
4. Delete the temporary files
5. Delete the `Processing...` message

---

## File Structure

```
tg-downloader-bot/
├─ main.go       # Main bot logic
├─ config.go     # Configuration handling
├─ bot.json      # User configuration
├─ README.md     # Project documentation
```

---

## Notes

* Preview sending may fail for unsupported formats; the bot will still attempt to send the original file.
* Telegram API has a **50 MB file size limit** for bots. Files larger than this may fail to upload.
* Ensure `yt-dlp` is executable and accessible (`chmod +x ./yt-dlp`).

---

## License

MIT License

---