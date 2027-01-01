package interchange

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/weaveclip/server/internal/ai"
)

// ---------------------------------------------------------------------------
// 导入：OpenFilm film.html → WeaveClip DSL
// ---------------------------------------------------------------------------

// AssetInfo 导入时素材解析器返回的素材信息。
type AssetInfo struct {
	ID       string  // DSL assetId（前端使用字符串 ID）
	Duration float64 // 素材时长（秒）；视频/音频未写 #t=out 时按此截断
	Width    int     // 素材像素宽（可选；用于把 OpenFilm 的盒子换算为 WeaveClip 的缩放比例）
	Height   int
}

// AssetResolver 把 film.html 里的 src（相对 film.html 的路径）解析为项目素材；找不到返回 ok=false。
type AssetResolver func(src string) (AssetInfo, bool)

// CaptionResolver 读取字幕文件内容（相对 film.html 的路径）。
type CaptionResolver func(src string) ([]byte, bool)

// ImportOptions 导入参数。
type ImportOptions struct {
	FPS             int             // 0 → DefaultFPS
	ResolveAsset    AssetResolver   // 必填：src → 素材
	ResolveCaption  CaptionResolver // 可选：字幕 VTT 内容；缺失则字幕轨跳过并告警
	LoadTimelineCSS bool            // 预留：film 级 <style> 无法映射到 DSL，当前始终告警
}

// ImportResult 导入结果。
type ImportResult struct {
	Timeline      *ai.DSLTimeline
	Warnings      []string
	ImportedClips int
	SkippedClips  int
	ImportedCues  int
}

type importer struct {
	opts     ImportOptions
	warnings []string
	seen     map[string]bool // 告警去重
	cssSeen  map[string]bool // CSS 属性告警去重
	idSeen   map[string]bool // 片段 ID 去重（DSL 校验要求全局唯一）

	trackMuted bool // 当前 section 带 muted：其下所有片段音量置 0
}

func (im *importer) warnf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if im.seen[msg] {
		return
	}
	im.seen[msg] = true
	im.warnings = append(im.warnings, msg)
}

// ImportOpenFilm 把解析后的 film.html 转为 WeaveClip 时间线 DSL。
func ImportOpenFilm(doc *OpenFilmDocument, opts ImportOptions) (*ImportResult, error) {
	if opts.ResolveAsset == nil {
		return nil, fmt.Errorf("ResolveAsset is required")
	}
	fps := opts.FPS
	if fps <= 0 {
		fps = DefaultFPS
	}
	im := &importer{opts: opts, seen: map[string]bool{}, cssSeen: map[string]bool{}, idSeen: map[string]bool{}}
	tl := &ai.DSLTimeline{Version: "1.0", FPS: fps, Canvas: ai.DSLCanvas{Width: doc.Width, Height: doc.Height}}

	vTracks := map[*OpenFilmTrack]*ai.DSLTrack{} // 原始 section → 视频轨
	aTracks := map[*OpenFilmTrack]*ai.DSLTrack{} // 原始 section → 音频轨（混放时拆出）
	videoN, audioN := 0, 0
	for ti := range doc.Tracks {
		sec := &doc.Tracks[ti]
		if sec.Hidden {
			im.warnf("track %s is hidden: skipped", trackLabel(sec))
			continue
		}
		im.trackMuted = sec.Muted
		for ci := range sec.Clips {
			clip := &sec.Clips[ci]
			if clip.Disabled {
				im.warnf("clip %q is disabled: skipped", clipLabel(clip))
				continue
			}
			if clip.Kind == ClipPage {
				continue // 解析阶段已告警
			}
			var target *ai.DSLTrack
			if clip.Kind == ClipAudio {
				target = aTracks[sec]
				if target == nil {
					audioN++
					target = &ai.DSLTrack{ID: fmt.Sprintf("a%d", audioN), Type: "audio", Name: fmt.Sprintf("Audio %d", audioN)}
					aTracks[sec] = target
				}
			} else {
				target = vTracks[sec]
				if target == nil {
					videoN++
					target = &ai.DSLTrack{ID: fmt.Sprintf("v%d", videoN), Type: "video", Name: fmt.Sprintf("Video %d", videoN)}
					vTracks[sec] = target
				}
			}
			im.appendClip(tl, target, clip)
		}
	}
	// 轨道顺序：视频轨（原始 section 顺序）在前，音频轨随后
	for ti := range doc.Tracks {
		if t, ok := vTracks[&doc.Tracks[ti]]; ok && len(t.Clips) > 0 {
			tl.Tracks = append(tl.Tracks, *t)
		}
	}
	for ti := range doc.Tracks {
		if t, ok := aTracks[&doc.Tracks[ti]]; ok && len(t.Clips) > 0 {
			tl.Tracks = append(tl.Tracks, *t)
		}
	}

	// 字幕轨
	captionN := 0
	for _, cap := range doc.Captions {
		if opts.ResolveCaption == nil {
			im.warnf("caption track %q: no caption resolver; skipped", cap.Src)
			continue
		}
		data, ok := opts.ResolveCaption(cap.Src)
		if !ok {
			im.warnf("caption track %q: file missing in import; skipped", cap.Src)
			continue
		}
		cues, err := ParseWebVTT(data)
		if err != nil {
			im.warnf("caption track %q: %v", cap.Src, err)
			continue
		}
		captionN++
		track := ai.DSLTrack{ID: fmt.Sprintf("t%d", captionN), Type: "text"}
		if cap.Label != "" {
			track.Name = cap.Label
		} else if cap.SrcLang != "" {
			track.Name = cap.SrcLang
		}
		for i, cue := range cues {
			clip := ai.DSLClip{
				ID:    im.uniqueID(fmt.Sprintf("%s-cue-%d", track.ID, i+1)),
				Type:  "text",
				Start: round3(cue.Start),
				End:   round3(cue.End),
				Text:  cue.Text,
				Style: map[string]any{"position": vttLineToPosition(cue.Line)},
			}
			track.Clips = append(track.Clips, clip)
		}
		if len(track.Clips) > 0 {
			tl.Tracks = append(tl.Tracks, track)
		}
	}

	tl.Duration = timelineEnd(tl)
	if tl.Duration <= 0 {
		return nil, fmt.Errorf("import produced no playable clips: resolve the media as project assets first")
	}
	if err := tl.ValidateStructure(); err != nil {
		return nil, fmt.Errorf("imported timeline is invalid: %w", err)
	}
	imported := 0
	for _, t := range tl.Tracks {
		imported += len(t.Clips)
	}
	return &ImportResult{
		Timeline: tl, Warnings: im.warnings,
		ImportedClips: imported,
	}, nil
}

func timelineEnd(tl *ai.DSLTimeline) float64 {
	end := 0.0
	for _, t := range tl.Tracks {
		for _, c := range t.Clips {
			if c.End > end {
				end = c.End
			}
		}
	}
	return round3(end)
}

func (im *importer) appendClip(tl *ai.DSLTimeline, track *ai.DSLTrack, clip *OpenFilmClip) {
	info, ok := im.opts.ResolveAsset(clip.Src)
	if !ok {
		im.warnf("clip %q: %q is not a project asset; skipped (upload the film's media first)", clipLabel(clip), clip.Src)
		return
	}
	dur, ok := clip.Duration(info.Duration)
	if !ok {
		im.warnf("clip %q: no #t=out and asset duration unknown; skipped", clipLabel(clip))
		return
	}
	dsl := ai.DSLClip{
		ID:      im.uniqueID(uniqueClipID(clip.ID, clip.Src)),
		AssetID: info.ID,
		Type:    string(clip.Kind),
		Start:   round3(clip.At),
		End:     round3(clip.At + dur),
		TrimIn:  round3(clip.In),
	}
	if clip.HasOut {
		dsl.TrimOut = round3(clip.Out)
	}
	if clip.Speed > 0 && math.Abs(clip.Speed-1) > 1e-9 {
		dsl.Speed = clip.Speed
	}
	vol := 1.0
	if clip.Volume != nil {
		vol = *clip.Volume
	}
	if clip.Muted || im.trackMuted {
		vol = 0
	}
	dsl.Volume = &vol

	params := map[string]any{}
	// 位置：OpenFilm 的盒子（舞台像素）→ WeaveClip 的缩放 + 相对画面中心的位移。
	left, hasLeft := cssPx(clip.Style["left"])
	top, hasTop := cssPx(clip.Style["top"])
	w, hasW := cssPx(clip.Style["width"])
	h, hasH := cssPx(clip.Style["height"])
	if hasW || hasH {
		var scale float64
		switch {
		case hasW && info.Width > 0:
			scale = w / float64(info.Width)
		case hasH && info.Height > 0:
			scale = h / float64(info.Height)
		case hasW:
			// 素材像素未知：按盒子占舞台宽度的比例近似（假定素材铺满舞台宽度）
			scale = w / float64(tl.Canvas.Width)
		default:
			scale = h / float64(tl.Canvas.Height)
		}
		params["scale"] = round3(math.Max(0.05, math.Min(20, scale)) * 100)
		boxW, boxH := w, h
		if !hasW && hasH && info.Height > 0 && info.Width > 0 {
			boxW = h * float64(info.Width) / float64(info.Height)
		}
		if !hasH && hasW && info.Height > 0 && info.Width > 0 {
			boxH = w * float64(info.Height) / float64(info.Width)
		}
		if !hasW && !hasH {
			boxW, boxH = float64(tl.Canvas.Width), float64(tl.Canvas.Height)
		}
		if hasLeft {
			params["posX"] = round3(left + boxW/2 - float64(tl.Canvas.Width)/2)
		}
		if hasTop {
			params["posY"] = round3(top + boxH/2 - float64(tl.Canvas.Height)/2)
		}
	}
	if rot, ok := cssDeg(clip.Style["rotate"]); ok {
		params["rotate"] = rot
	}
	if op, ok := cssNumber(clip.Style["opacity"]); ok {
		params["opacity"] = round3(math.Max(0, math.Min(1, op)) * 100)
	}
	if clip.Fades != nil {
		if clip.Fades.In > 0 {
			params["animIn"] = "fade"
		}
		if clip.Fades.Out > 0 {
			params["animOut"] = "fade"
		}
		if math.Abs(clip.Fades.In-WeaveAnimWindow) > 0.01 && clip.Fades.In > 0 ||
			math.Abs(clip.Fades.Out-WeaveAnimWindow) > 0.01 && clip.Fades.Out > 0 {
			im.warnf("clip %q: fades %.2fs/%.2fs approximated by WeaveClip's fixed %.2fs animation window",
				clipLabel(clip), clip.Fades.In, clip.Fades.Out, WeaveAnimWindow)
		}
	}
	if len(params) > 0 {
		dsl.Params = params
	}
	// 无法对应的 CSS 外观（圆角、滤镜、遮罩、LUT…）统一告警一次
	for k := range clip.Style {
		switch k {
		case "left", "top", "width", "height", "rotate", "opacity":
		default:
			if !im.cssSeen[k] {
				im.cssSeen[k] = true
				im.warnf("clip CSS %q is not carried into WeaveClip (looks are FFmpeg filters in WeaveClip)", k)
			}
		}
	}
	for _, u := range clip.Unsupported {
		im.warnf("clip %q: OpenFilm feature %q has no WeaveClip equivalent; imported without it", clipLabel(clip), u)
	}
	track.Clips = append(track.Clips, dsl)
}

// uniqueID 保证片段 ID 全局唯一：同名时追加 -2、-3…
func (im *importer) uniqueID(base string) string {
	id := base
	for n := 2; im.idSeen[id]; n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	im.idSeen[id] = true
	return id
}

func uniqueClipID(id, src string) string {
	base := id
	if base == "" {
		base = strings.TrimSuffix(pathBase(src), pathExt(src))
	}
	base = sanitizeID(base)
	if base == "" {
		base = "clip"
	}
	return base
}

func sanitizeID(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

func pathBase(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func pathExt(p string) string {
	base := pathBase(p)
	if i := strings.LastIndex(base, "."); i > 0 {
		return base[i:]
	}
	return ""
}

func cssPx(v string) (float64, bool) {
	v = strings.TrimSpace(strings.ToLower(v))
	v = strings.TrimSuffix(v, "px")
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

func cssNumber(v string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

func cssDeg(v string) (float64, bool) {
	v = strings.TrimSuffix(strings.TrimSpace(strings.ToLower(v)), "deg")
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

func vttLineToPosition(line string) string {
	line = strings.TrimSpace(line)
	if strings.HasSuffix(line, "%") {
		if f, err := strconv.ParseFloat(strings.TrimSuffix(line, "%"), 64); err == nil {
			switch {
			case f <= 25:
				return "top"
			case f < 75:
				return "center"
			default:
				return "bottom"
			}
		}
	}
	return "bottom"
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

func trackLabel(t *OpenFilmTrack) string {
	if t.ID != "" {
		return t.ID
	}
	return fmt.Sprintf("#%d", t.Index+1)
}

func clipLabel(c *OpenFilmClip) string {
	if c.ID != "" {
		return c.ID
	}
	return c.Src
}

// ---------------------------------------------------------------------------
// 导出：WeaveClip DSL → OpenFilm film.html + 字幕 VTT
// ---------------------------------------------------------------------------

// ExportOptions 导出参数。
type ExportOptions struct {
	// AssetSrc 返回素材相对 film.html 的路径（如 assets/a.mp4）；返回空串表示该素材不可引用，片段跳过并告警。
	AssetSrc func(assetID any) string
	FPS      int // 写入 data-openfilm-frame-cut；0 → 取时间线 fps
}

// Bundle 导出产物：film.html 与其引用的字幕文件（相对路径 → 内容）。
type Bundle struct {
	FilmHTML  []byte
	Subtitles map[string][]byte
	// Media 清单：film.html 引用的素材路径（调用方据此把媒体放进工程目录）
	Media []string
}

// ExportResult 导出结果与告警。
type ExportResult struct {
	Bundle   *Bundle
	Warnings []string
}

// ExportOpenFilm 把 WeaveClip 时间线导出为 OpenFilm 工程（协议 0.1）。
func ExportOpenFilm(tl *ai.DSLTimeline, opts ExportOptions) (*ExportResult, error) {
	if err := tl.ValidateStructure(); err != nil {
		return nil, fmt.Errorf("timeline is invalid: %w", err)
	}
	if opts.AssetSrc == nil {
		return nil, fmt.Errorf("AssetSrc is required")
	}
	fps := opts.FPS
	if fps <= 0 {
		fps = tl.FPS
	}
	if fps <= 0 {
		fps = DefaultFPS
	}
	res := &ExportResult{Bundle: &Bundle{Subtitles: map[string][]byte{}}}
	warn := func(format string, args ...any) {
		res.Warnings = append(res.Warnings, fmt.Sprintf(format, args...))
	}

	keyframes := map[string]bool{}
	var sections []string
	mediaSet := map[string]bool{}

	// 1. 字幕轨在最上（协议：字幕画在它下方所有轨道之上）
	subIdx := 0
	for ti := range tl.Tracks {
		track := tl.Tracks[ti]
		if track.Type != "text" || len(track.Clips) == 0 {
			continue
		}
		subIdx++
		rel := fmt.Sprintf("subtitles/%s.vtt", sanitizeID(track.ID))
		if subIdx > 1 && rel == "subtitles/.vtt" {
			rel = fmt.Sprintf("subtitles/t%d.vtt", subIdx)
		}
		cues, styleCSS := textClipsToCues(&track, warn)
		res.Bundle.Subtitles[rel] = RenderWebVTT(cues, styleCSS)
		// 协议严格校验：<track> 只允许 kind/src/srclang/label，多余属性（如 id）会被 OpenFilm 拒收
		attrs := fmt.Sprintf("kind=\"captions\" src=\"%s\" srclang=\"zh\" label=\"%s\"", html.EscapeString(rel), html.EscapeString(track.Name))
		sections = append(sections, fmt.Sprintf("<section>\n  <track %s>\n</section>", attrs))
	}

	// 2. 视频轨：WeaveClip 的主轨是第一条 video 轨，其余视频轨叠加其上；OpenFilm 第一个 section 在最上层，
	//    因此倒序输出。转场按协议用「重叠 + 淡入淡出」表达：带转场的后一片段放到交替 section 上并前移重叠量。
	var videoTracks []*ai.DSLTrack
	for ti := range tl.Tracks {
		if tl.Tracks[ti].Type == "video" {
			videoTracks = append(videoTracks, &tl.Tracks[ti])
		}
	}
	for i := len(videoTracks) - 1; i >= 0; i-- {
		track := videoTracks[i]
		if len(track.Clips) == 0 {
			continue
		}
		clips := sortedClips(track)
		mainSec, altSec := &strings.Builder{}, &strings.Builder{}
		cur := mainSec
		for ci := range clips {
			clip := clips[ci]
			// 与前一片段之间的转场：本片段放到交替 section、起点前移重叠量并淡入；前一片段淡出（见下）
			atShift, fadeIn := 0.0, 0.0
			if ci > 0 && clips[ci-1].Transition != "" {
				if ov := xfadeOverlap(clips[ci-1], clip); ov > 0 {
					atShift, fadeIn = -ov, ov
					if normalizeTransitionName(clips[ci-1].Transition) != "fade" {
						warn("transition %q before clip %q exported as a cross-fade (OpenFilm expresses transitions as overlapping fades)", clips[ci-1].Transition, clip.ID)
					}
					cur = altSec
				}
			} else {
				cur = mainSec
			}
			// 与后一片段之间的转场：本片段淡出
			fadeOut := 0.0
			if clip.Transition != "" && ci+1 < len(clips) {
				fadeOut = xfadeOverlap(clip, clips[ci+1])
			}
			if el, ok := exportVideoClip(tl, &clip, fps, atShift, fadeIn, fadeOut, keyframes, opts, warn, mediaSet); ok {
				fmt.Fprintf(cur, "  %s\n", el)
			}
		}
		if altSec.Len() > 0 {
			sections = append(sections, "<section>\n"+altSec.String()+"</section>")
		}
		sections = append(sections, "<section>\n"+mainSec.String()+"</section>")
	}

	// 3. 音频轨
	for ti := range tl.Tracks {
		track := tl.Tracks[ti]
		if track.Type != "audio" || len(track.Clips) == 0 {
			continue
		}
		var b strings.Builder
		for _, clip := range sortedClips(&track) {
			if el, ok := exportAudioClip(&clip, fps, opts, warn, mediaSet); ok {
				fmt.Fprintf(&b, "  %s\n", el)
			}
		}
		if b.Len() > 0 {
			sections = append(sections, "<section>\n"+b.String()+"</section>")
		}
	}

	// 片段元素里的 CSS 动画（上浮/渐显放大）需要的 @keyframes
	var style strings.Builder
	for _, name := range []string{"weave-rise-in", "weave-rise-out", "weave-zoom-in", "weave-zoom-out"} {
		if keyframes[name] {
			style.WriteString(openFilmKeyframes(name))
		}
	}

	film := fmt.Sprintf(`<!doctype html>
<html lang="zh">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=%d, height=%d">
<!-- Exported by WeaveClip. OpenFilm Protocol 0.1 (https://openfilm.dev). -->
<style>
%s</style>
</head>
<body>
%s
</body>
</html>
`, tl.Canvas.Width, tl.Canvas.Height, style.String(), strings.Join(sections, "\n"))
	res.Bundle.FilmHTML = []byte(film)
	for m := range mediaSet {
		res.Bundle.Media = append(res.Bundle.Media, m)
	}
	sort.Strings(res.Bundle.Media)
	return res, nil
}

func sortedClips(track *ai.DSLTrack) []ai.DSLClip {
	out := append([]ai.DSLClip(nil), track.Clips...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

// xfadeOverlap 与渲染编译器一致的转场重叠量。
func xfadeOverlap(a, b ai.DSLClip) float64 {
	la, lb := a.End-a.Start, b.End-b.Start
	if la <= 0.3 || lb <= 0.3 {
		return 0
	}
	return round3(math.Min(0.4, math.Min(la*0.4, lb*0.4)))
}

func normalizeTransitionName(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if i := strings.IndexAny(s, ":,"); i >= 0 {
		s = s[:i]
	}
	return s
}

func openFilmKeyframes(name string) string {
	switch name {
	case "weave-rise-in":
		return "@keyframes weave-rise-in { from { translate: 0 7vh; opacity: 0 } to { translate: 0 0; opacity: 1 } }\n"
	case "weave-rise-out":
		return "@keyframes weave-rise-out { from { translate: 0 0; opacity: 1 } to { translate: 0 -7vh; opacity: 0 } }\n"
	case "weave-zoom-in":
		return "@keyframes weave-zoom-in { from { scale: 0.88; opacity: 0 } to { scale: 1; opacity: 1 } }\n"
	case "weave-zoom-out":
		return "@keyframes weave-zoom-out { from { scale: 1; opacity: 1 } to { scale: 1.1; opacity: 0 } }\n"
	}
	return ""
}

// clipAnimKind 与渲染编译器 classifyAnim 相同的分类（none/fade/rise/zoom）。
func clipAnimKind(v string) string {
	s := strings.ToLower(strings.TrimSpace(v))
	switch {
	case s == "" || s == "none" || s == "无":
		return "none"
	case strings.Contains(s, "rise") || strings.Contains(s, "上浮") || strings.Contains(s, "slide"):
		return "rise"
	case strings.Contains(s, "zoom") || strings.Contains(s, "放大") || strings.Contains(s, "scale"):
		return "zoom"
	case strings.Contains(s, "fade") || strings.Contains(s, "淡入") || strings.Contains(s, "淡出") || strings.Contains(s, "渐显"):
		return "fade"
	default:
		return "none"
	}
}

// animWindowSec 入场/出场动画时长：与渲染编译器 animWindow 一致。
func animWindowSec(clipLen float64) float64 {
	d := WeaveAnimWindow
	if clipLen*0.4 < d {
		d = clipLen * 0.4
	}
	return d
}

// exportVideoClip 导出视频/图片片段；fadeIn/fadeOut 追加协议 overrides 的淡入淡出秒数（转场用）。
// exportVideoClip 导出视频/图片片段；atShift 为转场前移量（秒），fadeIn/fadeOut 为协议 overrides 的附加淡入淡出秒数。
func exportVideoClip(tl *ai.DSLTimeline, clip *ai.DSLClip, fps int, atShift, fadeIn, fadeOut float64,
	keyframes map[string]bool, opts ExportOptions, warn func(string, ...any), media map[string]bool) (string, bool) {
	src := opts.AssetSrc(clip.AssetID)
	if src == "" {
		warn("clip %q: asset is not referenceable; skipped from the OpenFilm export", clip.ID)
		return "", false
	}
	warnFastOnlyParams(clip, warn)
	media[src] = true
	length := round3(clip.End - clip.Start)
	frag := "#t="
	if clip.Type == "image" {
		frag += fmt.Sprintf("0,%.3f", length)
	} else {
		in := clip.TrimIn
		out := clip.TrimOut
		if out <= in {
			out = in + length*(clipSpeed(clip))
		}
		frag += fmt.Sprintf("%.3f,%.3f", in, out)
	}
	attrs := []string{}
	if id := sanitizeID(clip.ID); id != "" {
		attrs = append(attrs, fmt.Sprintf("id=\"%s\"", html.EscapeString(id)))
	}
	attrs = append(attrs, fmt.Sprintf("src=\"%s\"", html.EscapeString(src+frag)))
	attrs = append(attrs, fmt.Sprintf("at=\"%.3f\"", round3(math.Max(0, clip.Start+atShift))))
	if clip.Speed != 0 && math.Abs(clip.Speed-1) > 1e-9 {
		attrs = append(attrs, fmt.Sprintf("speed=\"%.3f\"", clip.Speed))
	}
	vol := 1.0
	if clip.Volume != nil {
		vol = *clip.Volume
	}
	if vol <= 0 {
		attrs = append(attrs, "muted")
	} else if math.Abs(vol-1) > 1e-3 {
		attrs = append(attrs, fmt.Sprintf("volume=\"%.3f\"", vol))
	}
	attrs = append(attrs, fmt.Sprintf("data-openfilm-frame-cut=\"%d\"", fps))

	// 位置与外观：WeaveClip 的缩放/位移/旋转/不透明度 → 协议的盒子与 CSS
	style := []string{}
	scale := clip.ParamFloat("scale", 100) / 100
	if scale < 0.05 {
		scale = 0.05
	}
	boxW := float64(tl.Canvas.Width) * scale
	boxH := float64(tl.Canvas.Height) * scale
	style = append(style,
		fmt.Sprintf("left: %.2fpx", (float64(tl.Canvas.Width)-boxW)/2+clip.ParamFloat("posX", 0)),
		fmt.Sprintf("top: %.2fpx", (float64(tl.Canvas.Height)-boxH)/2+clip.ParamFloat("posY", 0)),
		fmt.Sprintf("width: %.2fpx", boxW),
		fmt.Sprintf("height: %.2fpx", boxH),
	)
	if rot := clip.ParamFloat("rotate", 0); math.Abs(rot) > 0.01 {
		style = append(style, fmt.Sprintf("rotate: %.3fdeg", rot))
	}
	if op := clip.ParamFloat("opacity", 100) / 100; op < 0.999 {
		style = append(style, fmt.Sprintf("opacity: %.3f", math.Max(0, op)))
	}
	if f := cssFilterFor(clip); f != "" {
		style = append(style, "filter: "+f)
	}
	if clip.ParamBool("cutout", false) || clip.ParamFloat("cutout", 0) != 0 {
		color := strings.TrimPrefix(clip.ParamString("cutoutColor", "00FF00"), "#")
		style = append(style, "--of-cutout: 1", "--of-cutout-mode: 3", "--of-cutout-color: #"+sanitizeHex(color))
	}

	// 动画：fade → overrides.fade；rise/zoom → CSS 动画（keyframes 写进 film <style>）
	animIn, animOut := clipAnimKind(clip.ParamString("animIn", "none")), clipAnimKind(clip.ParamString("animOut", "none"))
	d := animWindowSec(length)
	animations := []string{}
	if animIn == "fade" && d > 0.05 {
		fadeIn = math.Max(fadeIn, d)
	}
	if animOut == "fade" && d > 0.05 {
		fadeOut = math.Max(fadeOut, d)
	}
	if animIn == "rise" || animIn == "zoom" {
		name := "weave-" + animIn + "-in"
		keyframes[name] = true
		animations = append(animations, fmt.Sprintf("%s %.3fs ease-out both", name, d))
	}
	if animOut == "rise" || animOut == "zoom" {
		name := "weave-" + animOut + "-out"
		keyframes[name] = true
		animations = append(animations, fmt.Sprintf("%s %.3fs ease-in calc(var(--clip-length) - %.3fs) both", name, d, d))
	}
	if len(animations) > 0 {
		style = append(style, "animation: "+strings.Join(animations, ", "))
	}
	attrs = append(attrs, fmt.Sprintf("style=\"%s\"", html.EscapeString(strings.Join(style, "; "))))
	if fadeIn > 0 || fadeOut > 0 {
		in := 0.0
		if fadeIn >= length {
			in = math.Max(0, length/2)
		} else {
			in = fadeIn
		}
		out := 0.0
		if fadeOut > 0 && fadeOut < length-in {
			out = fadeOut
		}
		attrs = append(attrs, fmt.Sprintf("overrides='%s'", fmt.Sprintf(`[{"fade":[%.3f,%.3f]}]`, in, out)))
	}
	tag := "video"
	if clip.Type == "image" {
		return "<img " + strings.Join(attrs, " ") + ">", true
	}
	return "<" + tag + " " + strings.Join(attrs, " ") + "></" + tag + ">", true
}

// warnFastOnlyParams 快速模式（FFmpeg）独有、OpenFilm 导出无法携带的参数逐条告警（WO17）。
func warnFastOnlyParams(clip *ai.DSLClip, warn func(string, ...any)) {
	if clip.ParamBool("denoise", false) {
		warn("clip %q: audio denoise is a fast-mode (FFmpeg) feature; not carried into the OpenFilm export", clip.ID)
	}
	if clip.ParamBool("interp", false) {
		warn("clip %q: frame interpolation (minterpolate) is a fast-mode (FFmpeg) feature; not carried into the OpenFilm export", clip.ID)
	}
	if v, ok := clip.Params["pitch"]; ok {
		if b, isBool := v.(bool); isBool && !b {
			warn("clip %q: pitch preservation toggle is a fast-mode (FFmpeg) feature; OpenFilm keeps pitch by its own resampling", clip.ID)
		}
	}
}

// clipSpeed 片段速度的归一化值（0 视为 1）。
func clipSpeed(c *ai.DSLClip) float64 {
	if c.Speed <= 0 {
		return 1
	}
	return c.Speed
}

func exportAudioClip(clip *ai.DSLClip, fps int, opts ExportOptions, warn func(string, ...any), media map[string]bool) (string, bool) {
	src := opts.AssetSrc(clip.AssetID)
	if src == "" {
		warn("clip %q: asset is not referenceable; skipped from the OpenFilm export", clip.ID)
		return "", false
	}
	warnFastOnlyParams(clip, warn)
	media[src] = true
	length := round3(clip.End - clip.Start)
	in := clip.TrimIn
	out := clip.TrimOut
	if out <= in {
		out = in + length*clipSpeed(clip)
	}
	attrs := []string{}
	if id := sanitizeID(clip.ID); id != "" {
		attrs = append(attrs, fmt.Sprintf("id=\"%s\"", html.EscapeString(id)))
	}
	attrs = append(attrs, fmt.Sprintf("src=\"%s\"", html.EscapeString(fmt.Sprintf("%s#t=%.3f,%.3f", src, in, out))))
	attrs = append(attrs, fmt.Sprintf("at=\"%.3f\"", round3(clip.Start)))
	if clip.Speed != 0 && math.Abs(clip.Speed-1) > 1e-9 {
		attrs = append(attrs, fmt.Sprintf("speed=\"%.3f\"", clip.Speed))
	}
	vol := 1.0
	if clip.Volume != nil {
		vol = *clip.Volume
	}
	if vol <= 0 {
		attrs = append(attrs, "muted")
	} else if math.Abs(vol-1) > 1e-3 {
		attrs = append(attrs, fmt.Sprintf("volume=\"%.3f\"", vol))
	}
	attrs = append(attrs, fmt.Sprintf("data-openfilm-frame-cut=\"%d\"", fps))
	animIn, animOut := clipAnimKind(clip.ParamString("animIn", "none")), clipAnimKind(clip.ParamString("animOut", "none"))
	d := animWindowSec(length)
	fadeIn, fadeOut := 0.0, 0.0
	if animIn == "fade" && d > 0.05 {
		fadeIn = d
	}
	if animOut == "fade" && d > 0.05 {
		fadeOut = d
	}
	if fadeIn > 0 || fadeOut > 0 {
		attrs = append(attrs, fmt.Sprintf("overrides='%s'", fmt.Sprintf(`[{"fade":[%.3f,%.3f]}]`, fadeIn, fadeOut)))
	}
	return "<audio " + strings.Join(attrs, " ") + "></audio>", true
}

// cssFilterFor 把 WeaveClip 的亮度/对比度与氛围特效映射为 CSS filter（近似）。
func cssFilterFor(clip *ai.DSLClip) string {
	var parts []string
	if clip.Brightness != nil {
		b := *clip.Brightness
		if math.Abs(b) > 1 {
			b = b / 100
		}
		parts = append(parts, fmt.Sprintf("brightness(%.3f)", 1+clamp(b, -1, 1)))
	}
	if clip.Contrast != nil {
		c := *clip.Contrast
		if math.Abs(c) > 1 {
			c = c / 100
		}
		parts = append(parts, fmt.Sprintf("contrast(%.3f)", 1+clamp(c, -1, 1)))
	}
	switch strings.ToLower(clip.EffectType) {
	case "vivid":
		parts = append(parts, "saturate(1.4)")
	case "mono":
		parts = append(parts, "grayscale(1)")
	case "vintage":
		parts = append(parts, "sepia(0.45)", "contrast(0.95)")
	}
	return strings.Join(parts, " ")
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func sanitizeHex(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if len(out) == 6 {
		return out
	}
	return "00ff00"
}

// textClipsToCues 文本轨 → VTT cue 与 ::cue 样式（取第一条带样式的片段，整轨统一）。
func textClipsToCues(track *ai.DSLTrack, warn func(string, ...any)) ([]VTTCue, string) {
	cues := make([]VTTCue, 0, len(track.Clips))
	var styleCSS string
	for _, clip := range sortedClips(track) {
		if v, ok := clip.Style["animation"].(string); ok {
			a := strings.ToLower(strings.TrimSpace(v))
			if a != "" && a != "none" {
				warn("caption %q: animation %q is a fast-mode (ASS) feature; WebVTT ::cue cannot animate, exported as static text", clip.ID, v)
			}
		}
		line := "90%"
		if pos, ok := clip.Style["position"].(string); ok {
			switch pos {
			case "top":
				line = "10%"
			case "center":
				line = "50%"
			}
		}
		text := clip.Text
		if text == "" {
			continue
		}
		cues = append(cues, VTTCue{Start: clip.Start, End: clip.End, Text: text, Line: line})
		if styleCSS == "" {
			styleCSS = cueStyle(clip.Style)
		}
	}
	return cues, styleCSS
}

func cueStyle(style map[string]any) string {
	var decls []string
	if color, ok := style["color"].(string); ok && strings.HasPrefix(color, "#") && len(color) >= 4 {
		decls = append(decls, "color: "+color)
	}
	if font, ok := style["font"].(string); ok && strings.TrimSpace(font) != "" {
		decls = append(decls, "font-family: \""+strings.ReplaceAll(font, "\"", "")+"\"")
	}
	switch size := style["size"].(type) {
	case float64:
		if size > 0 {
			decls = append(decls, fmt.Sprintf("font-size: %.0fpx", size))
		}
	case string:
		if s := strings.TrimSpace(size); s != "" {
			decls = append(decls, "font-size: "+s)
		}
	}
	if len(decls) == 0 {
		return ""
	}
	return "::cue {\n  " + strings.Join(decls, ";\n  ") + ";\n}"
}
