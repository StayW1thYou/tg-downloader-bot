package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const MaxUploadBytes int64 = 50 * 1024 * 1024

type Update struct {
	UpdateID int      `json:"update_id"`
	Message  *Message `json:"message"`
}

type Message struct {
	MessageID int    `json:"message_id"`
	Chat      Chat   `json:"chat"`
	Text      string `json:"text"`
}

type Chat struct {
	ID int64 `json:"id"`
}

type UpdateResp struct {
	Ok     bool     `json:"ok"`
	Result []Update `json:"result"`
}

func apiBase() string {
	return "https://api.telegram.org/bot" + Cfg.Token
}

func sendMessage(chatID int64, text string, replyTo int) (bool, int) {
	payload := map[string]interface{}{
		"chat_id": chatID,
		"text":    text,
	}
	if replyTo != 0 {
		payload["reply_to_message_id"] = replyTo
	}
	b, err := json.Marshal(payload)
	if err != nil {
		fmt.Println("sendMessage marshal error:", err)
		return false, 0
	}
	resp, err := http.Post(apiBase()+"/sendMessage", "application/json", bytes.NewReader(b))
	if err != nil {
		fmt.Println("sendMessage http error:", err)
		return false, 0
	}
	defer resp.Body.Close()
	var r struct {
		Ok     bool `json:"ok"`
		Result struct {
			MessageID int `json:"message_id"`
		} `json:"result"`
		Description string `json:"description"`
		ErrorCode   int    `json:"error_code"`
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Println("sendMessage read body error:", err)
		return false, 0
	}
	if err := json.Unmarshal(body, &r); err != nil {
		fmt.Println("sendMessage unmarshal error:", err, string(body))
		return false, 0
	}
	if !r.Ok {
		fmt.Println("sendMessage api error:", r.ErrorCode, r.Description, string(body))
		return false, 0
	}
	return true, r.Result.MessageID
}

func deleteMessage(chatID int64, messageID int) bool {
	payload := map[string]interface{}{
		"chat_id":    chatID,
		"message_id": messageID,
	}
	b, err := json.Marshal(payload)
	if err != nil {
		fmt.Println("deleteMessage marshal error:", err)
		return false
	}
	resp, err := http.Post(apiBase()+"/deleteMessage", "application/json", bytes.NewReader(b))
	if err != nil {
		fmt.Println("deleteMessage http error:", err)
		return false
	}
	defer resp.Body.Close()
	var r struct {
		Ok          bool   `json:"ok"`
		Description string `json:"description"`
		ErrorCode   int    `json:"error_code"`
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Println("deleteMessage read body error:", err)
		return false
	}
	if err := json.Unmarshal(body, &r); err != nil {
		fmt.Println("deleteMessage unmarshal error:", err, string(body))
		return false
	}
	if !r.Ok {
		fmt.Println("deleteMessage api error:", r.ErrorCode, r.Description)
		return false
	}
	return true
}

func sendMultipart(method, fieldName string, chatID int64, replyTo int, filePath string) bool {
	f, err := os.Open(filePath)
	if err != nil {
		fmt.Println("open file error:", err)
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		fmt.Println("stat file error:", err)
		return false
	}
	if info.Size() > MaxUploadBytes {
		fmt.Println("file too large:", filePath, info.Size())
		return false
	}
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	contentType := mw.FormDataContentType()
	go func() {
		defer pw.Close()
		_ = mw.WriteField("chat_id", strconv.FormatInt(chatID, 10))
		if replyTo != 0 {
			_ = mw.WriteField("reply_to_message_id", strconv.Itoa(replyTo))
		}
		part, err := mw.CreateFormFile(fieldName, filepath.Base(filePath))
		if err != nil {
			pw.CloseWithError(err)
			return
		}
		if _, err := io.Copy(part, f); err != nil {
			pw.CloseWithError(err)
			return
		}
		mw.Close()
	}()
	req, err := http.NewRequest("POST", apiBase()+"/"+method, pr)
	if err != nil {
		fmt.Println("NewRequest error:", err)
		pr.Close()
		return false
	}
	req.Header.Set("Content-Type", contentType)
	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Println("upload http error:", err)
		pr.Close()
		return false
	}
	defer resp.Body.Close()
	var r struct {
		Ok          bool   `json:"ok"`
		Description string `json:"description"`
		ErrorCode   int    `json:"error_code"`
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Println("upload read body error:", err)
		return false
	}
	if err := json.Unmarshal(body, &r); err != nil {
		fmt.Println("upload unmarshal error:", err, string(body))
		return false
	}
	if !r.Ok {
		fmt.Println("upload api error:", r.ErrorCode, r.Description, string(body))
		return false
	}
	return true
}

func trySendPreview(chatID int64, replyTo int, filePath string) bool {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp":
		return sendMultipart("sendPhoto", "photo", chatID, replyTo, filePath)
	case ".mp4", ".mov", ".mkv", ".webm", ".avi", ".flv", ".ogg":
		return sendMultipart("sendVideo", "video", chatID, replyTo, filePath)
	default:
		return false
	}
}

func handleText(chatID int64, origMessageID int, text string) {
	if !strings.HasPrefix(text, "http") {
		return
	}
	okProc, procMsgID := sendMessage(chatID, "Processing...", origMessageID)
	_ = okProc
	tmpDir, err := os.MkdirTemp(Cfg.DownloadDir, "job-")
	if err != nil {
		if procMsgID != 0 {
			deleteMessage(chatID, procMsgID)
		}
		sendMessage(chatID, "Internal error.", origMessageID)
		return
	}
	defer os.RemoveAll(tmpDir)
	outTemplate := filepath.Join(tmpDir, "%(title)s.%(ext)s")
	cmd := exec.Command(Cfg.YtDlpPath, "-o", outTemplate, text)
	cmd.Env = os.Environ()
	if err := cmd.Run(); err != nil {
		if procMsgID != 0 {
			deleteMessage(chatID, procMsgID)
		}
		sendMessage(chatID, "Download failed.", origMessageID)
		return
	}
	entries, _ := os.ReadDir(tmpDir)
	if len(entries) == 0 {
		if procMsgID != 0 {
			deleteMessage(chatID, procMsgID)
		}
		sendMessage(chatID, "Download failed.", origMessageID)
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		fp := filepath.Join(tmpDir, e.Name())
		mode := Cfg.Mode
		sendPreview := mode == "preview" || mode == "both"
		sendFile := mode == "file" || mode == "both"
		if sendPreview {
			trySendPreview(chatID, origMessageID, fp)
			if mode == "preview" {
				info, err := os.Stat(fp)
				if err != nil || info.Size() > MaxUploadBytes {
					os.Remove(fp)
					continue
				}
			}
		}
		if sendFile {
			sent := false
			for i := 0; i < 3; i++ {
				if sendMultipart("sendDocument", "document", chatID, origMessageID, fp) {
					sent = true
					break
				}
				time.Sleep(2 * time.Second)
			}
			if !sent {
				sendMessage(chatID, "Send failed.", origMessageID)
			}
		}
		os.Remove(fp)
	}
	if procMsgID != 0 {
		deleteMessage(chatID, procMsgID)
	}
}

func main() {
	LoadConfig()
	os.MkdirAll(Cfg.DownloadDir, 0755)
	offset := 0
	for {
		resp, err := http.Get(apiBase() + "/getUpdates?timeout=30&offset=" + strconv.Itoa(offset))
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		var ur UpdateResp
		if err := json.Unmarshal(body, &ur); err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		for _, u := range ur.Result {
			offset = u.UpdateID + 1
			if u.Message == nil || u.Message.Text == "" {
				continue
			}
			go handleText(u.Message.Chat.ID, u.Message.MessageID, u.Message.Text)
		}
	}
}
