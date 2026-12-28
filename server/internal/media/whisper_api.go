package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// TranscribeWithAPI 调用 OpenAI 兼容的 /audio/transcriptions（Whisper）接口进行语音转文字。
// 适用于未安装本地 whisper CLI 的 Docker/生产环境。返回结构与本地 whisper 一致：{text, segments:[{start,end,text}]}。
func TranscribeWithAPI(ctx context.Context, apiKey, baseURL, model, localFile string) (map[string]any, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("whisper api key not configured")
	}
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	baseURL = strings.TrimRight(baseURL, "/")
	if model == "" {
		model = "whisper-1"
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	// 对大于 20MB 或非 OpenAI 白名单后缀的文件，先用 ffmpeg 抽取 16kHz 单声道 MP3 音轨以压缩体积
	uploadPath := localFile
	cleanup := func() {}
	info, statErr := os.Stat(localFile)
	needExtract := (statErr == nil && info.Size() > 20<<20) || !isOpenAIAudioExt(localFile)
	if needExtract {
		if ffPath, err := exec.LookPath("ffmpeg"); err == nil {
			tmpDir, mkErr := os.MkdirTemp("", "weaveclip-whisper-*")
			if mkErr == nil {
				mp3Path := filepath.Join(tmpDir, "audio.mp3")
				cmd := exec.CommandContext(ctx, ffPath, "-hide_banner", "-loglevel", "error", "-y", "-i", localFile, "-vn", "-ac", "1", "-ar", "16000", "-b:a", "64k", mp3Path)
				if runErr := cmd.Run(); runErr == nil {
					uploadPath = mp3Path
					cleanup = func() { _ = os.RemoveAll(tmpDir) }
				} else {
					_ = os.RemoveAll(tmpDir)
				}
			}
		}
	}
	defer cleanup()

	// OpenAI Whisper API 上限为 25MB；超过上限时明确报错，绝不把超大文件读入内存或发给接口
	const maxWhisperAPIMediaBytes int64 = 25 * 1000 * 1000
	if st, stErr := os.Stat(uploadPath); stErr != nil {
		return nil, fmt.Errorf("stat audio file: %w", stErr)
	} else if st.Size() > maxWhisperAPIMediaBytes {
		return nil, fmt.Errorf("audio for Whisper API is %.1f MB, exceeds 25 MB limit (ffmpeg compression unavailable or insufficient)", float64(st.Size())/(1024*1024))
	}

	f, err := os.Open(uploadPath)
	if err != nil {
		return nil, fmt.Errorf("open audio file: %w", err)
	}
	defer f.Close()

	// 使用 io.Pipe 流式构造 multipart，内存占用恒定（数十 KB），不随音频体积线性增长
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	contentType := mw.FormDataContentType()
	go func() {
		part, wErr := mw.CreateFormFile("file", filepath.Base(uploadPath))
		if wErr == nil {
			_, wErr = io.Copy(part, f)
		}
		if wErr == nil {
			wErr = mw.WriteField("model", model)
		}
		if wErr == nil {
			wErr = mw.WriteField("response_format", "verbose_json")
		}
		if closeErr := mw.Close(); wErr == nil {
			wErr = closeErr
		}
		_ = pw.CloseWithError(wErr)
	}()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/audio/transcriptions", pr)
	if err != nil {
		_ = pr.Close()
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", contentType)

	resp, err := (&http.Client{Timeout: 0}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("whisper api request: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, fmt.Errorf("read whisper api response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("whisper api status %d: %.200s", resp.StatusCode, string(data))
	}

	var parsed struct {
		Text     string `json:"text"`
		Segments []struct {
			Start float64 `json:"start"`
			End   float64 `json:"end"`
			Text  string  `json:"text"`
		} `json:"segments"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("parse whisper api output: %w", err)
	}
	result := map[string]any{"text": parsed.Text}
	segments := make([]map[string]any, 0, len(parsed.Segments))
	for _, s := range parsed.Segments {
		segments = append(segments, map[string]any{"start": s.Start, "end": s.End, "text": s.Text})
	}
	result["segments"] = segments
	return result, nil
}

func isOpenAIAudioExt(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".mp3", ".mp4", ".mpeg", ".mpga", ".m4a", ".wav", ".webm":
		return true
	}
	return false
}

// ErrWhisperUnavailable 本地 whisper CLI 与 Whisper API Key 均不可用。
var ErrWhisperUnavailable = errors.New("whisper not available")

// TranscribeAuto 优先使用本地 whisper CLI，否则在有 OpenAI 兼容 Key 时走 Whisper API。
func TranscribeAuto(ctx context.Context, localFile, apiKey, baseURL string) (map[string]any, error) {
	if whisperPath, err := exec.LookPath("whisper"); err == nil {
		return Transcribe(ctx, whisperPath, localFile)
	}
	if strings.TrimSpace(apiKey) != "" {
		return TranscribeWithAPI(ctx, apiKey, baseURL, "", localFile)
	}
	return nil, ErrWhisperUnavailable
}

// WhisperAvailable 返回本地 whisper CLI 或 API Key 是否至少具备一种可用转写通道。
func WhisperAvailable(apiKey string) bool {
	if _, err := exec.LookPath("whisper"); err == nil {
		return true
	}
	return strings.TrimSpace(apiKey) != ""
}
