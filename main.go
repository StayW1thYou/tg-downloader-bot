package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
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
	req, err := http.NewRequest("POST", apiBase()+"/sendMessage", bytes.NewReader(b))
	if err != nil {
		fmt.Println("sendMessage NewRequest error:", err)
		return false, 0
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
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
	req, err := http.NewRequest("POST", apiBase()+"/deleteMessage", bytes.NewReader(b))
	if err != nil {
		fmt.Println("deleteMessage NewRequest error:", err)
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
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

func sendDocumentStream(chatID int64, replyTo int, filePath string) bool {
	finfo, err := os.Stat(filePath)
	if err != nil {
		fmt.Println("stat error:", err)
		return false
	}
	if finfo.Size() > MaxUploadBytes {
		fmt.Println("file too large:", filePath, finfo.Size())
		return false
	}
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	req, err := http.NewRequest("POST", apiBase()+"/sendDocument", pr)
	if err != nil {
		fmt.Println("NewRequest error:", err)
		_ = pr.Close()
		return false
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	go func() {
		defer pw.Close()
		_ = mw.WriteField("chat_id", strconv.FormatInt(chatID, 10))
		if replyTo != 0 {
			_ = mw.WriteField("reply_to_message_id", strconv.Itoa(replyTo))
		}
		part, err := mw.CreateFormFile("document", filepath.Base(filePath))
		if err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		f, err := os.Open(filePath)
		if err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		_, err = io.Copy(part, f)
		_ = f.Close()
		if err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		_ = mw.Close()
	}()
	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Println("sendDocument http error:", err)
		_ = pr.Close()
		return false
	}
	defer resp.Body.Close()
	var r struct {
		Ok          bool   `json:"ok"`
		Description string `json:"description"`
		ErrorCode   int    `json:"error_code"`
	}
	body, _ := io.ReadAll(resp.Body)
	if err := json.Unmarshal(body, &r); err != nil {
		fmt.Println("sendDocument unmarshal error:", err, string(body))
		return false
	}
	if !r.Ok {
		fmt.Println("sendDocument api error:", r.ErrorCode, r.Description, string(body))
		return false
	}
	return true
}

func sendMediaGroupChunk(chatID int64, replyTo int, files []string) bool {
	if len(files) == 0 {
		return true
	}
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	req, err := http.NewRequest("POST", apiBase()+"/sendMediaGroup", pr)
	if err != nil {
		_ = pr.Close()
		return false
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	go func() {
		defer pw.Close()
		_ = mw.WriteField("chat_id", strconv.FormatInt(chatID, 10))
		if replyTo != 0 {
			_ = mw.WriteField("reply_to_message_id", strconv.Itoa(replyTo))
		}
		media := make([]map[string]string, 0, len(files))
		for i := range files {
			field := fmt.Sprintf("file%d", i)
			ext := strings.ToLower(filepath.Ext(files[i]))
			mediaType := "photo"
			if ext == ".mp4" || ext == ".mov" || ext == ".mkv" || ext == ".webm" || ext == ".avi" {
				mediaType = "video"
			}
			media = append(media, map[string]string{
				"type":  mediaType,
				"media": "attach://" + field,
			})
		}
		mediaJSON, _ := json.Marshal(media)
		_ = mw.WriteField("media", string(mediaJSON))
		for i := range files {
			field := fmt.Sprintf("file%d", i)
			part, err := mw.CreateFormFile(field, filepath.Base(files[i]))
			if err != nil {
				_ = pw.CloseWithError(err)
				return
			}
			f, err := os.Open(files[i])
			if err != nil {
				_ = pw.CloseWithError(err)
				return
			}
			_, err = io.Copy(part, f)
			_ = f.Close()
			if err != nil {
				_ = pw.CloseWithError(err)
				return
			}
		}
		_ = mw.Close()
	}()
	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Println("sendMediaGroup http error:", err)
		_ = pr.Close()
		return false
	}
	defer resp.Body.Close()
	var r struct {
		Ok          bool   `json:"ok"`
		Description string `json:"description"`
		ErrorCode   int    `json:"error_code"`
	}
	body, _ := io.ReadAll(resp.Body)
	if err := json.Unmarshal(body, &r); err != nil {
		fmt.Println("sendMediaGroup unmarshal error:", err, string(body))
		return false
	}
	if !r.Ok {
		fmt.Println("sendMediaGroup api error:", r.ErrorCode, r.Description, string(body))
		return false
	}
	return true
}

func sendMediaGroup(chatID int64, replyTo int, files []string) bool {
	if len(files) == 0 {
		return true
	}
	limit := 10
	for i := 0; i < len(files); i += limit {
		end := i + limit
		if end > len(files) {
			end = len(files)
		}
		chunk := files[i:end]
		ok := sendMediaGroupChunk(chatID, replyTo, chunk)
		if !ok {
			return false
		}
		replyTo = 0
	}
	return true
}

func createZip(dest string, files []string) (string, error) {
	zf, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	defer zf.Close()
	zw := zip.NewWriter(zf)
	for _, fp := range files {
		info, err := os.Stat(fp)
		if err != nil {
			_ = zw.Close()
			return "", err
		}
		fh, err := zip.FileInfoHeader(info)
		if err != nil {
			_ = zw.Close()
			return "", err
		}
		fh.Name = filepath.Base(fp)
		fh.Method = zip.Deflate
		w, err := zw.CreateHeader(fh)
		if err != nil {
			_ = zw.Close()
			return "", err
		}
		f, err := os.Open(fp)
		if err != nil {
			_ = zw.Close()
			return "", err
		}
		_, err = io.Copy(w, f)
		_ = f.Close()
		if err != nil {
			_ = zw.Close()
			return "", err
		}
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	return dest, nil
}

func extractDownloadLinksFromHTML(htmlStr string) ([]string, error) {
	doc, err := html.Parse(strings.NewReader(htmlStr))
	if err != nil {
		return nil, err
	}
	var links []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			var href, class string
			for _, a := range n.Attr {
				if a.Key == "href" {
					href = a.Val
				}
				if a.Key == "class" {
					class = a.Val
				}
			}
			if href != "" && strings.Contains(class, "download-btn") {
				if strings.HasPrefix(href, "//") {
					href = "https:" + href
				} else if strings.HasPrefix(href, "/") {
					href = "https://threadsv.com" + href
				}
				links = append(links, href)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return links, nil
}

func threadsDownloader(targetURL string) ([]string, error) {
	payload := map[string]interface{}{
		"token": "29ae809a4f98ebee39d8d683f851fc86",
		"url":   targetURL,
		"lang":  "en",
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest("POST", "https://threadsv.com/get-thr", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Referer", "https://threadsv.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Cookie", "PHPSESSID=l7cec5kqiqlt2mce3q03in0jo9")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("threads service status %s", resp.Status)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var res struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return nil, err
	}
	if res.HTML == "" {
		return nil, fmt.Errorf("no html in response")
	}
	return extractDownloadLinksFromHTML(res.HTML)
}

func getFilenameFromResp(resp *http.Response, rawurl string) string {
	cd := resp.Header.Get("Content-Disposition")
	if cd != "" {
		if idx := strings.Index(cd, "filename="); idx != -1 {
			fn := cd[idx+len("filename="):]
			fn = strings.Trim(fn, "\"'")
			if fn != "" {
				return fn
			}
		}
	}
	u, err := url.Parse(rawurl)
	if err == nil {
		base := filepath.Base(u.Path)
		if base != "" && base != "/" && base != "." {
			return base
		}
	}
	return ""
}

func downloadFileToTemp(downloadURL, dir string) (string, error) {
	req, err := http.NewRequest("GET", downloadURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("download status %s", resp.Status)
	}
	buf := make([]byte, 512)
	n, _ := io.ReadFull(resp.Body, buf)
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = http.DetectContentType(buf[:n])
	}
	exts, _ := mime.ExtensionsByType(ct)
	ext := ".bin"
	if len(exts) > 0 {
		ext = exts[0]
	} else {
		if strings.HasPrefix(ct, "image/") {
			ext = ".jpg"
		} else if strings.HasPrefix(ct, "video/") {
			ext = ".mp4"
		}
	}
	name := getFilenameFromResp(resp, downloadURL)
	if name == "" {
		name = fmt.Sprintf("file_%d%s", time.Now().UnixNano(), ext)
	} else {
		if filepath.Ext(name) == "" {
			name = name + ext
		}
	}
	dest := filepath.Join(dir, name)
	out, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	if n > 0 {
		if _, err := out.Write(buf[:n]); err != nil {
			_ = out.Close()
			return "", err
		}
	}
	_, err = io.Copy(out, resp.Body)
	_ = out.Close()
	if err != nil {
		return "", err
	}
	return dest, nil
}

func collectFilesFromDir(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		files = append(files, filepath.Join(dir, e.Name()))
	}
	return files, nil
}

func classifyFiles(files []string) (media []string, docs []string) {
	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f))
		if ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".webp" || ext == ".gif" {
			media = append(media, f)
		} else if ext == ".mp4" || ext == ".mov" || ext == ".mkv" || ext == ".webm" || ext == ".avi" {
			media = append(media, f)
		} else {
			docs = append(docs, f)
		}
	}
	return
}

func handleThreads(chatID int64, origMsgID int, text string, procMsgID int) {
	tmpDir, err := os.MkdirTemp(Cfg.DownloadDir, "threads-")
	if err != nil {
		if procMsgID != 0 {
			_ = deleteMessage(chatID, procMsgID)
		}
		_, _ = sendMessage(chatID, "Internal error.", origMsgID)
		return
	}
	defer os.RemoveAll(tmpDir)
	links, err := threadsDownloader(text)
	if err != nil || len(links) == 0 {
		if procMsgID != 0 {
			_ = deleteMessage(chatID, procMsgID)
		}
		_, _ = sendMessage(chatID, "Download failed.", origMsgID)
		return
	}
	var downloaded []string
	for _, l := range links {
		if l == "https://threadsv.com/" {
			continue
		}
		fp, err := downloadFileToTemp(l, tmpDir)
		if err != nil {
			fmt.Println("downloadFileToTemp error:", err)
			continue
		}
		downloaded = append(downloaded, fp)
	}
	if len(downloaded) == 0 {
		if procMsgID != 0 {
			_ = deleteMessage(chatID, procMsgID)
		}
		_, _ = sendMessage(chatID, "No downloadable files found.", origMsgID)
		return
	}
	media, docs := classifyFiles(downloaded)
	if len(media) > 0 {
		_ = sendMediaGroup(chatID, origMsgID, media)
	}
	if len(docs) > 0 {
		zipPath := filepath.Join(tmpDir, "docs.zip")
		zp, err := createZip(zipPath, docs)
		if err != nil {
			for _, d := range docs {
				for i := 0; i < 3; i++ {
					if sendDocumentStream(chatID, origMsgID, d) {
						break
					}
					time.Sleep(2 * time.Second)
				}
			}
		} else {
			info, err := os.Stat(zp)
			if err == nil && info.Size() <= MaxUploadBytes {
				for i := 0; i < 3; i++ {
					if sendDocumentStream(chatID, origMsgID, zp) {
						break
					}
					time.Sleep(2 * time.Second)
				}
			} else {
				for _, d := range docs {
					for i := 0; i < 3; i++ {
						if sendDocumentStream(chatID, origMsgID, d) {
							break
						}
						time.Sleep(2 * time.Second)
					}
				}
			}
		}
	}
	if procMsgID != 0 {
		_ = deleteMessage(chatID, procMsgID)
	}
}

func handleCobalt(chatID int64, origMsgID int, text string, procMsgID int) {
	tmpDir, err := os.MkdirTemp(Cfg.DownloadDir, "cobalt-")
	if err != nil {
		handleYtDlp(chatID, origMsgID, text, procMsgID)
		return
	}
	defer os.RemoveAll(tmpDir)

	payload := map[string]string{"url": text}
	b, _ := json.Marshal(payload)

	req, err := http.NewRequest("POST", Cfg.CobaltAPI, bytes.NewReader(b))
	if err != nil {
		handleYtDlp(chatID, origMsgID, text, procMsgID)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0")

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		handleYtDlp(chatID, origMsgID, text, procMsgID)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	var res map[string]interface{}
	if err := json.Unmarshal(body, &res); err != nil {
		handleYtDlp(chatID, origMsgID, text, procMsgID)
		return
	}

	var media []string
	var docs []string

	if picker, ok := res["picker"].([]interface{}); ok {
		for _, item := range picker {
			if m, ok := item.(map[string]interface{}); ok {
				urlStr, okURL := m["url"].(string)
				typ, okType := m["type"].(string)
				if okURL && urlStr != "" {
					name := fmt.Sprintf("file_%d", time.Now().UnixNano())
					if fn, ok := m["filename"].(string); ok && fn != "" {
						name = fn
					}
					dest := filepath.Join(tmpDir, name)
					if err := downloadDirect(urlStr, dest); err == nil {
						if okType && (typ == "photo" || typ == "video") {
							media = append(media, dest)
						} else {
							docs = append(docs, dest)
						}
					}
				}
			}
		}
	} else if urlStr, ok := res["url"].(string); ok && urlStr != "" {
		name := fmt.Sprintf("file_%d", time.Now().UnixNano())
		if fn, ok := res["filename"].(string); ok && fn != "" {
			name = fn
		}
		dest := filepath.Join(tmpDir, name)
		if err := downloadDirect(urlStr, dest); err == nil {
			media = append(media, dest)
		}
	}

	if len(media) == 0 && len(docs) == 0 {
		handleYtDlp(chatID, origMsgID, text, procMsgID)
		return
	}

	if len(media) > 0 {
		_ = sendMediaGroup(chatID, origMsgID, media)
	}
	if len(docs) > 0 {
		for _, d := range docs {
			sendDocumentStream(chatID, origMsgID, d)
		}
	}

	if procMsgID != 0 {
		_ = deleteMessage(chatID, procMsgID)
	}
}

func downloadDirect(fileURL, dest string) error {
	req, _ := http.NewRequest("GET", fileURL, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0")
	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("bad status %s", resp.Status)
	}
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, resp.Body)
	return err
}

func handleYtDlp(chatID int64, origMsgID int, text string, procMsgID int) {
	tmpDir, err := os.MkdirTemp(Cfg.DownloadDir, "job-")
	if err != nil {
		if procMsgID != 0 {
			_ = deleteMessage(chatID, procMsgID)
		}
		_, _ = sendMessage(chatID, "Internal error.", origMsgID)
		return
	}
	defer os.RemoveAll(tmpDir)
	outTemplate := filepath.Join(tmpDir, "%(title)s.%(ext)s")
	cmd := exec.Command(Cfg.YtDlpPath, "-o", outTemplate, text)
	cmd.Env = os.Environ()
	if err := cmd.Run(); err != nil {
		if procMsgID != 0 {
			_ = deleteMessage(chatID, procMsgID)
		}
		_, _ = sendMessage(chatID, "Download failed.", origMsgID)
		return
	}
	files, err := collectFilesFromDir(tmpDir)
	if err != nil || len(files) == 0 {
		if procMsgID != 0 {
			_ = deleteMessage(chatID, procMsgID)
		}
		_, _ = sendMessage(chatID, "Download failed.", origMsgID)
		return
	}
	media, docs := classifyFiles(files)
	if len(media) > 0 {
		_ = sendMediaGroup(chatID, origMsgID, media)
	}
	if len(docs) > 0 {
		zipPath := filepath.Join(tmpDir, "docs.zip")
		zp, err := createZip(zipPath, docs)
		if err != nil {
			for _, d := range docs {
				for i := 0; i < 3; i++ {
					if sendDocumentStream(chatID, origMsgID, d) {
						break
					}
					time.Sleep(2 * time.Second)
				}
			}
		} else {
			info, err := os.Stat(zp)
			if err == nil && info.Size() <= MaxUploadBytes {
				for i := 0; i < 3; i++ {
					if sendDocumentStream(chatID, origMsgID, zp) {
						break
					}
					time.Sleep(2 * time.Second)
				}
			} else {
				for _, d := range docs {
					for i := 0; i < 3; i++ {
						if sendDocumentStream(chatID, origMsgID, d) {
							break
						}
						time.Sleep(2 * time.Second)
					}
				}
			}
		}
	}
	if procMsgID != 0 {
		_ = deleteMessage(chatID, procMsgID)
	}
}

func handleText(chatID int64, origMsgID int, text string) {
	if !strings.HasPrefix(text, "http") {
		return
	}
	_, procMsgID := sendMessage(chatID, "Processing...", origMsgID)
	defer func() {
		if procMsgID != 0 {
			_ = deleteMessage(chatID, procMsgID)
		}
	}()

	if strings.Contains(text, "threads.com") {
		handleThreads(chatID, origMsgID, text, procMsgID)
		return
	}

	if strings.Contains(text, "instagram.com") || strings.Contains(text, "xiaohongshu.com") || strings.Contains(text, "xhslink.com") {
		handleCobalt(chatID, origMsgID, text, procMsgID)
		return
	}

	handleYtDlp(chatID, origMsgID, text, procMsgID)
}

func main() {
	LoadConfig()
	_ = os.MkdirAll(Cfg.DownloadDir, 0755)
	offset := 0
	for {
		resp, err := http.Get(apiBase() + "/getUpdates?timeout=30&offset=" + strconv.Itoa(offset))
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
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
