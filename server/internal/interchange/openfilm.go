// Package interchange 实现 WeaveClip 时间线 DSL 与 OpenFilm（MIT，https://openfilm.dev）影片协议 0.1 的双向互通。
//
// OpenFilm 的影片是一个网页 film.html：每个 <section> 是一条轨道，轨道里的 <video>/<img>/<audio>/<iframe>
// 是片段（位置、裁切、速度、音量、淡入淡出都是属性与 CSS），字幕是 WebVTT 字幕轨。WeaveClip 的时间线是
// DSL（轨道 + 片段 + params）。两者的渲染引擎不同（OpenFilm 用 Chromium 逐帧绘制网页，WeaveClip 用 FFmpeg），
// 因此集成的落点是协议互通：把 OpenFilm 工程导入为 WeaveClip 时间线，把 WeaveClip 时间线导出为可被
// OpenFilm Studio / 任意智能体继续编辑的 film.html。
//
// 协议参考：OpenFilm 仓库 plugins/film/SPEC.md（OpenFilm Protocol 0.1）。
// 本包是独立实现（Go），仅遵循协议文本；不包含 OpenFilm 源代码。
package interchange

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"

	xhtml "golang.org/x/net/html"
)

// DefaultFPS 导入时 OpenFilm 未声明帧率（协议以秒计时，不含帧率）采用的默认值。
const DefaultFPS = 30

// DefaultStageWidth / DefaultStageHeight 协议规定无 viewport 时的舞台尺寸。
const (
	DefaultStageWidth  = 1920
	DefaultStageHeight = 1080
)

// WeaveAnimWindow WeaveClip 入场/出场动画固定时长上限（与渲染编译器 animWindow 一致）。
const WeaveAnimWindow = 0.35

// OpenFilmClipKind film.html 片段元素类型。
type OpenFilmClipKind string

const (
	ClipVideo   OpenFilmClipKind = "video"
	ClipImage   OpenFilmClipKind = "image"
	ClipAudio   OpenFilmClipKind = "audio"
	ClipPage    OpenFilmClipKind = "page"
	ClipUnknown OpenFilmClipKind = "unknown"
)

// Fades 片段自身的 overrides 淡入淡出（秒）。
type Fades struct {
	In  float64
	Out float64
}

// OpenFilmClip film.html 中的一个片段元素。
type OpenFilmClip struct {
	Kind          OpenFilmClipKind
	ID            string
	Src           string // 去掉媒体片段（#t=…）后的相对路径，已 path.Clean
	In            float64
	Out           float64
	HasFragment   bool // src 带 #t=
	HasOut        bool // #t=in,out 给出了 out
	HasTrack      bool // #track=N
	AudioTrack    int
	At            float64
	Speed         float64
	Volume        *float64
	Muted         bool
	Disabled      bool
	Reverse       bool
	Style         map[string]string // style 属性解析后的声明（键小写）
	Fades         *Fades
	DataSoundRole string
	// Unsupported 该片段上存在但 WeaveClip 无法对应的协议特性（speed-curve、页面 overrides、LUT 等）。
	Unsupported []string
	Line        int
}

// Duration 片段在时间线上的时长；视频/音频未给 out 且无素材时长时返回 ok=false。
func (c *OpenFilmClip) Duration(assetDuration float64) (float64, bool) {
	speed := c.Speed
	if speed <= 0 {
		speed = 1
	}
	var src float64
	switch {
	case c.HasOut:
		src = c.Out - c.In
	case c.Kind == ClipImage || c.Kind == ClipPage:
		return 0, false // 静止画面/页面必须有 #t=0,长度
	case assetDuration > c.In:
		src = assetDuration - c.In
	default:
		return 0, false
	}
	if src <= 0 {
		return 0, false
	}
	return src / speed, true
}

// OpenFilmTrack film.html 中的一个 <section>。
type OpenFilmTrack struct {
	Index  int
	ID     string
	Hidden bool
	Muted  bool
	Locked bool
	Clips  []OpenFilmClip
}

// OpenFilmCaptionTrack 字幕轨（<track kind="captions|subtitles">）。
type OpenFilmCaptionTrack struct {
	Kind    string
	Src     string
	SrcLang string
	Label   string
	ID      string
}

// OpenFilmDocument 解析后的 film.html。
type OpenFilmDocument struct {
	Width    int
	Height   int
	Style    string // film.html <head> 内 <style> 文本
	Tracks   []OpenFilmTrack
	Captions []OpenFilmCaptionTrack
}

// ParseResult 解析结果与警告（无法对应到 WeaveClip 的协议特性不阻断导入，逐条报告）。
type ParseResult struct {
	Doc      *OpenFilmDocument
	Warnings []string
}

func (r *ParseResult) warnf(format string, args ...any) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, args...))
}

// ParseOpenFilm 解析 film.html（协议 0.1）。
func ParseOpenFilm(data []byte) (*ParseResult, error) {
	res := &ParseResult{Doc: &OpenFilmDocument{Width: DefaultStageWidth, Height: DefaultStageHeight}}
	doc := res.Doc
	z := xhtml.NewTokenizer(strings.NewReader(string(data)))
	inHead := false
	inStyle := false
	var styleBuf strings.Builder
	var section *OpenFilmTrack
	sectionDepth := 0

	for {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			break
		}
		switch tt {
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			tok := z.Token()
			name := strings.ToLower(tok.Data)
			attrs := attrMap(tok.Attr)
			switch name {
			case "head":
				inHead = true
			case "meta":
				if inHead && strings.EqualFold(attrs["name"], "viewport") {
					w, h, err := parseViewport(attrs["content"])
					if err != nil {
						res.warnf("viewport %q: %v", attrs["content"], err)
					} else {
						doc.Width, doc.Height = w, h
					}
				}
			case "style":
				inStyle = true
				styleBuf.Reset()
			case "section":
				sectionDepth++
				if sectionDepth == 1 {
					tr := OpenFilmTrack{Index: len(doc.Tracks)}
					tr.ID = attrs["id"]
					tr.Hidden = hasAttr(tok, "hidden")
					tr.Muted = hasAttr(tok, "muted")
					tr.Locked = hasAttr(tok, "locked")
					doc.Tracks = append(doc.Tracks, tr)
					section = &doc.Tracks[len(doc.Tracks)-1]
				}
			case "video", "img", "audio", "iframe":
				if sectionDepth == 0 || section == nil {
					res.warnf("<%s> outside a <section> is ignored", name)
					continue
				}
				clip, warns := parseClip(name, tok, res)
				section.Clips = append(section.Clips, clip)
				_ = warns
			case "track":
				if section == nil {
					continue
				}
				kind := strings.ToLower(attrs["kind"])
				if kind != "captions" && kind != "subtitles" {
					res.warnf("<track kind=%q> is not supported; only captions/subtitles", kind)
					continue
				}
				src, err := cleanSrc(attrs["src"])
				if err != nil {
					res.warnf("<track> src %q: %v", attrs["src"], err)
					continue
				}
				doc.Captions = append(doc.Captions, OpenFilmCaptionTrack{
					Kind: kind, Src: src, SrcLang: attrs["srclang"], Label: attrs["label"], ID: attrs["id"],
				})
			}
		case xhtml.EndTagToken:
			name := strings.ToLower(z.Token().Data)
			switch name {
			case "head":
				inHead = false
			case "style":
				if inStyle {
					if inHead {
						doc.Style = styleBuf.String()
					}
					inStyle = false
				}
			case "section":
				if sectionDepth > 0 {
					sectionDepth--
					if sectionDepth == 0 {
						section = nil
					}
				}
			}
		case xhtml.TextToken:
			if inStyle {
				styleBuf.Write(z.Text())
			}
		}
	}
	if len(doc.Tracks) == 0 && len(doc.Captions) == 0 {
		return nil, fmt.Errorf("no <section> tracks found: not an OpenFilm film.html")
	}
	return res, nil
}

func attrMap(attrs []xhtml.Attribute) map[string]string {
	m := make(map[string]string, len(attrs))
	for _, a := range attrs {
		m[strings.ToLower(a.Key)] = a.Val
	}
	return m
}

func hasAttr(tok xhtml.Token, name string) bool {
	for _, a := range tok.Attr {
		if strings.EqualFold(a.Key, name) {
			return true
		}
	}
	return false
}

// parseViewport 解析 <meta name="viewport" content="width=1080, height=1920">。
func parseViewport(content string) (int, int, error) {
	w, h := 0, 0
	for _, part := range strings.Split(content, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		v, err := strconv.Atoi(strings.TrimSpace(kv[1]))
		if err != nil {
			return 0, 0, fmt.Errorf("invalid %s", kv[0])
		}
		switch strings.ToLower(strings.TrimSpace(kv[0])) {
		case "width":
			w = v
		case "height":
			h = v
		}
	}
	if w <= 0 || h <= 0 {
		return 0, 0, fmt.Errorf("width and height required")
	}
	return w, h, nil
}

// cleanSrc 规范化相对路径，拒绝绝对路径与目录穿越。
func cleanSrc(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("empty src")
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "//") || strings.HasPrefix(raw, "data:") {
		return "", fmt.Errorf("remote sources are not supported")
	}
	if strings.HasPrefix(raw, "/") {
		return "", fmt.Errorf("absolute paths are not supported")
	}
	if u, err := url.Parse(raw); err == nil && u.Scheme != "" {
		return "", fmt.Errorf("unsupported scheme")
	}
	p := path.Clean(raw)
	if p == ".." || strings.HasPrefix(p, "../") {
		return "", fmt.Errorf("path escapes the project")
	}
	return p, nil
}

var knownClipAttrs = map[string]bool{
	"id": true, "src": true, "at": true, "speed": true, "volume": true, "muted": true, "disabled": true,
	"reverse": true, "speed-curve": true, "size": true, "class": true, "style": true, "overrides": true,
	"alt": true, "title": true, "lang": true, "dir": true, "data-sound-role": true, "data-openfilm-loop": true,
	"data-openfilm-frame-cut": true, "width": true, "height": true, "poster": true, "playsinline": true,
	"preload": true, "controls": true, "autoplay": true, "loop": true,
}

// parseClip 解析片段元素。
func parseClip(name string, tok xhtml.Token, res *ParseResult) (OpenFilmClip, []string) {
	attrs := attrMap(tok.Attr)
	clip := OpenFilmClip{ID: attrs["id"], Speed: 1, Style: map[string]string{}}
	switch name {
	case "video":
		clip.Kind = ClipVideo
	case "img":
		clip.Kind = ClipImage
	case "audio":
		clip.Kind = ClipAudio
	case "iframe":
		clip.Kind = ClipPage
	}
	src := attrs["src"]
	if i := strings.Index(src, "#"); i >= 0 {
		clip.HasFragment = true
		if err := parseMediaFragment(src[i+1:], &clip, res); err != nil {
			res.warnf("clip %q: %v", clip.ID, err)
		}
		src = src[:i]
	}
	if clip.Kind != ClipPage {
		p, err := cleanSrc(src)
		if err != nil {
			res.warnf("clip %q: src %q: %v", clip.ID, attrs["src"], err)
			clip.Disabled = true
		} else {
			clip.Src = p
		}
	} else {
		clip.Src = src
		res.warnf("page clip %q (%s): web pages cannot be rendered by WeaveClip and are skipped", clip.ID, src)
	}
	clip.Muted = hasAttr(tok, "muted")
	clip.Disabled = clip.Disabled || hasAttr(tok, "disabled")
	clip.Reverse = hasAttr(tok, "reverse")
	if clip.Reverse {
		clip.Unsupported = append(clip.Unsupported, "reverse")
	}
	clip.DataSoundRole = attrs["data-sound-role"]
	if v, ok := parseFloatAttr(attrs, "at"); ok {
		if v < 0 {
			res.warnf("clip %q: negative at %v ignored", clip.ID, v)
		} else {
			clip.At = v
		}
	}
	if v, ok := parseFloatAttr(attrs, "speed"); ok && v > 0 {
		clip.Speed = v
	}
	if v, ok := parseFloatAttr(attrs, "volume"); ok {
		clip.Volume = &v
	}
	if hasAttr(tok, "speed-curve") {
		clip.Unsupported = append(clip.Unsupported, "speed-curve")
	}
	if hasAttr(tok, "size") {
		clip.Unsupported = append(clip.Unsupported, "size")
	}
	for k := range attrs {
		if !knownClipAttrs[k] && !strings.HasPrefix(k, "data-") && !strings.HasPrefix(k, "aria-") {
			res.warnf("clip %q: unknown attribute %q ignored", clip.ID, k)
		}
	}
	clip.Style = parseInlineStyle(attrs["style"])
	if raw := attrs["overrides"]; strings.TrimSpace(raw) != "" {
		parseOverrides(raw, &clip, res)
	}
	return clip, nil
}

// parseMediaFragment 解析 #t=in,out 与 #track=N。
func parseMediaFragment(frag string, clip *OpenFilmClip, res *ParseResult) error {
	for _, part := range strings.Split(frag, "&") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch strings.ToLower(kv[0]) {
		case "t":
			bounds := strings.SplitN(kv[1], ",", 2)
			in, err := strconv.ParseFloat(bounds[0], 64)
			if err != nil || in < 0 {
				return fmt.Errorf("invalid #t= fragment")
			}
			clip.In = in
			if len(bounds) == 2 {
				out, err := strconv.ParseFloat(bounds[1], 64)
				if err != nil || out <= in {
					return fmt.Errorf("invalid #t= out point")
				}
				clip.Out = out
				clip.HasOut = true
			}
		case "track":
			n, err := strconv.Atoi(kv[1])
			if err != nil || n < 1 {
				return fmt.Errorf("invalid #track")
			}
			clip.HasTrack = true
			clip.AudioTrack = n
			clip.Unsupported = append(clip.Unsupported, "#track")
		}
	}
	return nil
}

// parseInlineStyle 解析 style 属性为声明表。
func parseInlineStyle(style string) map[string]string {
	out := map[string]string{}
	for _, decl := range strings.Split(style, ";") {
		kv := strings.SplitN(decl, ":", 2)
		if len(kv) != 2 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(kv[0]))
		v := strings.TrimSpace(kv[1])
		if k != "" && v != "" {
			out[k] = v
		}
	}
	return out
}

// parseOverrides 解析 overrides 属性：仅无 at 的片段自身条目可部分对应（fade），其余报告不支持。
func parseOverrides(raw string, clip *OpenFilmClip, res *ParseResult) {
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		res.warnf("clip %q: overrides is not valid JSON: %v", clip.ID, err)
		return
	}
	for _, e := range entries {
		if _, hasAt := e["at"]; hasAt {
			clip.Unsupported = append(clip.Unsupported, "page overrides")
			continue
		}
		if f, ok := e["fade"]; ok {
			var pair []float64
			if err := json.Unmarshal(f, &pair); err == nil && len(pair) == 2 && pair[0] >= 0 && pair[1] >= 0 {
				clip.Fades = &Fades{In: pair[0], Out: pair[1]}
			} else {
				res.warnf("clip %q: invalid fade override ignored", clip.ID)
			}
		}
		for _, k := range []string{"volume", "audio", "voiceClean", "audioRepair"} {
			if _, ok := e[k]; ok {
				clip.Unsupported = append(clip.Unsupported, k)
			}
		}
	}
}

func parseFloatAttr(attrs map[string]string, key string) (float64, bool) {
	v, ok := attrs[key]
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

// ---- VTT ----

// VTTCue 一条字幕。
type VTTCue struct {
	Start float64
	End   float64
	Text  string // 多行以 \n 连接
	Line  string // 原始 line 设置（如 90%），可为空
}

// ParseWebVTT 解析 WebVTT 字幕（忽略 NOTE/STYLE/REGION 块，保留 cue 文本与 line 设置）。
func ParseWebVTT(data []byte) ([]VTTCue, error) {
	s := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(s, "\n")
	if len(lines) == 0 || !strings.HasPrefix(strings.TrimLeft(lines[0], "\ufeff"), "WEBVTT") {
		return nil, fmt.Errorf("not a WebVTT file")
	}
	var cues []VTTCue
	for i := 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "NOTE") || strings.HasPrefix(line, "STYLE") || strings.HasPrefix(line, "REGION") {
			for i+1 < len(lines) && strings.TrimSpace(lines[i+1]) != "" {
				i++
			}
			continue
		}
		if !strings.Contains(line, "-->") {
			continue // cue 标识行
		}
		timing := strings.SplitN(line, "-->", 2)
		start := parseVTTTime(strings.TrimSpace(timing[0]))
		if start < 0 {
			return nil, fmt.Errorf("invalid cue start time %q", timing[0])
		}
		endPart := strings.TrimSpace(timing[1])
		end, settings := parseVTTTimeWithSettings(endPart)
		if end <= start {
			return nil, fmt.Errorf("cue end %v before start %v", end, start)
		}
		var text []string
		for i+1 < len(lines) && strings.TrimSpace(lines[i+1]) != "" {
			i++
			text = append(text, strings.TrimSpace(lines[i]))
		}
		joined := strings.Join(text, "\n")
		joined = stripVTTMarkup(joined)
		if strings.TrimSpace(joined) == "" {
			continue
		}
		cues = append(cues, VTTCue{Start: start, End: end, Text: joined, Line: settings["line"]})
	}
	return cues, nil
}

func parseVTTTime(s string) float64 {
	t, _ := parseVTTTimeWithSettings(s)
	return t
}

func parseVTTTimeWithSettings(s string) (float64, map[string]string) {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return 0, nil
	}
	settings := map[string]string{}
	for _, f := range fields[1:] {
		kv := strings.SplitN(f, ":", 2)
		if len(kv) == 2 {
			settings[kv[0]] = kv[1]
		}
	}
	t := fields[0]
	hours := 0.0
	rest := t
	if strings.Count(t, ":") == 2 {
		parts := strings.SplitN(t, ":", 3)
		h, err := strconv.ParseFloat(parts[0], 64)
		if err != nil {
			return 0, settings
		}
		hours = h
		rest = parts[1] + ":" + parts[2]
	}
	m := strings.SplitN(rest, ":", 2)
	if len(m) != 2 {
		return 0, settings
	}
	min, err1 := strconv.ParseFloat(m[0], 64)
	sec, err2 := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
	if err1 != nil || err2 != nil {
		return 0, settings
	}
	return hours*3600 + min*60 + sec, settings
}

// stripVTTMarkup 去掉 <c>、<v 名字>、<00:00:01.000> 标签，保留文本。
func stripVTTMarkup(s string) string {
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch r {
		case '<':
			inTag = true
		case '>':
			inTag = false
		default:
			if !inTag {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

// FormatVTTTime 秒 → HH:MM:SS.mmm。
func FormatVTTTime(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	ms := int(math.Round(sec * 1000))
	h := ms / 3600000
	ms %= 3600000
	m := ms / 60000
	ms %= 60000
	s := ms / 1000
	ms %= 1000
	return fmt.Sprintf("%02d:%02d:%02d.%03d", h, m, s, ms)
}

// RenderWebVTT 生成带可选 STYLE 块的 WebVTT。
func RenderWebVTT(cues []VTTCue, styleCSS string) []byte {
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	if strings.TrimSpace(styleCSS) != "" {
		b.WriteString("STYLE\n")
		for _, line := range strings.Split(strings.TrimSpace(styleCSS), "\n") {
			b.WriteString(line)
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	sorted := append([]VTTCue(nil), cues...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Start < sorted[j].Start })
	for _, c := range sorted {
		line := ""
		if c.Line != "" {
			line = " line:" + c.Line
		}
		b.WriteString(fmt.Sprintf("%s --> %s%s\n%s\n\n", FormatVTTTime(c.Start), FormatVTTTime(c.End), line, c.Text))
	}
	return []byte(b.String())
}
