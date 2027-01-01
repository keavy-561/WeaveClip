// Package render Video DSL → FFmpeg 编译器（工单 B17）。
// 纯函数：输入 DSL 与素材本地路径，输出 ffmpeg 命令步骤与 ASS 字幕内容。
package render

import (
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"

	"github.com/weaveclip/server/internal/ai"
)

// Step 一条 ffmpeg 命令。
type Step struct {
	Desc string   `json:"desc"`
	Args []string `json:"args"`
}

// xfadeTransitions 白名单：transition 来自 DSL（PUT /timeline、chat 的 LLM 输出均可能携带
// 任意字符串），未校验直接拼入 filter_complex 可打碎滤镜链甚至注入滤镜参数（工单 WO8-02）。
var xfadeTransitions = map[string]bool{
	"fade": true, "wipeleft": true, "wiperight": true, "wipeup": true, "wipedown": true,
	"slideleft": true, "slideright": true, "slideup": true, "slidedown": true,
	"circlecrop": true, "rectcrop": true, "distance": true, "fadeblack": true, "fadewhite": true,
	"radial": true, "smoothleft": true, "smoothright": true, "smoothup": true, "smoothdown": true,
	"circleopen": true, "circleclose": true, "vertopen": true, "vertclose": true,
	"horzopen": true, "horzclose": true, "dissolve": true, "pixelize": true,
	"diagtl": true, "diagtr": true, "diagbl": true, "diagbr": true,
	"hlslice": true, "hrslice": true, "vuslice": true, "vdslice": true,
	"hblur": true, "fadegrays": true, "wipetl": true, "wipetr": true, "wipebl": true, "wipebr": true,
	"squeezeh": true, "squeezev": true,
}

// Plan 编译产物：按序执行的命令 + 副产物文件内容。
type Plan struct {
	Steps         []Step  `json:"steps"`
	Output        string  `json:"output"`
	Subtitles     string  `json:"subtitles"` // ASS 字幕内容（有时间轴字幕时非空）
	SubtitleFile  string  `json:"subtitleFile,omitempty"`
	Extension     string  `json:"extension"`   // .mp4 / .mov / .webm
	ContentType   string  `json:"contentType"` // video/mp4 等
	TotalDuration float64 `json:"totalDuration"`
}

// Options 编译选项。
type Options struct {
	Width           int
	Height          int
	FPS             int
	WorkDir         string
	Output          string          // 最终输出文件名（含扩展名）
	CRF             string          // 保留兼容字段
	FFmpegPath      string          // 可执行文件路径（默认 ffmpeg），Args[0] 使用
	Format          string          // mp4（默认）| mov | webm
	Quality         string          // high | mid（默认）| low
	AssetAudio      map[string]bool // assetKey → 是否有音频流（nil 时按非图片推断）
	TargetLUFS      float64         // 目标综合响度，0 表示默认 -14 LUFS
	DisableLoudnorm bool            // 关闭响度归一（测试或已母带素材）
}

// FormatInfo 返回归一化格式名、文件扩展名与 MIME 类型；不支持的格式返回 error。
func FormatInfo(format string) (canonical, ext, contentType string, err error) {
	f := strings.ToLower(strings.TrimSpace(format))
	if f == "" {
		f = "mp4"
	}
	m, ok := formatMeta[f]
	if !ok {
		return "", "", "", fmt.Errorf("unsupported format %q (supported: mp4, mov, webm)", format)
	}
	return f, m.ext, m.contentType, nil
}

var formatMeta = map[string]struct {
	ext         string
	contentType string
}{
	"mp4":  {".mp4", "video/mp4"},
	"mov":  {".mov", "video/quicktime"},
	"webm": {".webm", "video/webm"},
}

// Compile 把 DSL 编译为 ffmpeg 命令计划。
// 覆盖主视频轨（含图片素材、速度、调色、变换、转场与黑场空隙）、叠加画中画轨（位置/缩放/旋转/透明度/抠像）、
// 原声与多音轨混音（变速变调、音量、降噪、adelay 对齐、响度防削波）以及带样式的 ASS 字幕烧录。
func Compile(dsl *ai.DSLTimeline, assetFiles map[string]string, opt Options) (*Plan, error) {
	if dsl == nil {
		return nil, fmt.Errorf("nil timeline")
	}
	if opt.Width <= 0 || opt.Height <= 0 {
		if dsl.Canvas.Width > 0 && dsl.Canvas.Height > 0 {
			opt.Width, opt.Height = dsl.Canvas.Width, dsl.Canvas.Height
		} else {
			opt.Width, opt.Height = 1080, 1920
		}
	}
	if opt.FPS <= 0 {
		opt.FPS = dsl.FPS
		if opt.FPS <= 0 {
			opt.FPS = 30
		}
	}
	opt.Format = strings.ToLower(strings.TrimSpace(opt.Format))
	meta, ok := formatMeta[opt.Format]
	if !ok {
		opt.Format = "mp4"
		meta = formatMeta["mp4"]
	}
	if opt.Output == "" {
		opt.Output = "output" + meta.ext
	}
	if opt.WorkDir == "" {
		opt.WorkDir = "/tmp"
	}
	if opt.FFmpegPath == "" {
		opt.FFmpegPath = "ffmpeg"
	}

	mainTrack := firstVideoTrack(dsl)
	if mainTrack == nil || len(mainTrack.Clips) == 0 {
		return nil, fmt.Errorf("no video clips to render")
	}
	clips := append([]ai.DSLClip(nil), mainTrack.Clips...)
	sort.SliceStable(clips, func(i, j int) bool { return clips[i].Start < clips[j].Start })

	// 收集去重输入素材（assetKey → inputIndex）
	inputs := make([]string, 0)
	inputIdx := map[string]int{}
	usedAsMedia := map[string]bool{}
	registerInput := func(key string) (int, error) {
		src, ok := assetFiles[key]
		if !ok {
			return -1, fmt.Errorf("asset %s file not provided", key)
		}
		if idx, exists := inputIdx[key]; exists {
			return idx, nil
		}
		inputIdx[key] = len(inputs)
		inputs = append(inputs, src)
		return inputIdx[key], nil
	}

	for i := range clips {
		key := clipAssetKey(&clips[i])
		if key == "" {
			return nil, fmt.Errorf("video clip %s missing assetId", clips[i].ID)
		}
		if _, err := registerInput(key); err != nil {
			return nil, err
		}
		usedAsMedia[key] = true
	}

	// PiP 叠加轨（除主轨外的所有视频轨）
	pipItems := make([]pipItem, 0)
	for ti := range dsl.Tracks {
		tr := &dsl.Tracks[ti]
		if tr.Type != "video" || tr.ID == mainTrack.ID || len(tr.Clips) == 0 {
			continue
		}
		sub := append([]ai.DSLClip(nil), tr.Clips...)
		sort.SliceStable(sub, func(i, j int) bool { return sub[i].Start < sub[j].Start })
		for ci := range sub {
			c := sub[ci]
			key := clipAssetKey(&c)
			if key == "" {
				continue
			}
			if _, err := registerInput(key); err != nil {
				return nil, err
			}
			usedAsMedia[key] = true
			pipItems = append(pipItems, pipItem{clip: c, itemIndex: len(pipItems)})
		}
	}

	// 音频轨片段：所有 audio 轨的所有片段均参与混音
	type audioItem struct {
		clip      ai.DSLClip
		inputIdx  int
		loopInput bool
	}
	audioItems := make([]audioItem, 0)
	for ti := range dsl.Tracks {
		tr := &dsl.Tracks[ti]
		if tr.Type != "audio" || len(tr.Clips) == 0 {
			continue
		}
		for ci := range tr.Clips {
			c := tr.Clips[ci]
			key := clipAssetKey(&c)
			if key == "" {
				continue
			}
			idx, err := registerInput(key)
			if err != nil {
				return nil, err
			}
			src := assetFiles[key]
			loop := !usedAsMedia[key] && isAudioFileExt(src)
			audioItems = append(audioItems, audioItem{clip: c, inputIdx: idx, loopInput: loop})
		}
	}

	inputArgs := []string{opt.FFmpegPath, "-hide_banner", "-y"}
	for i, src := range inputs {
		if isImageFile(src) {
			inputArgs = append(inputArgs, "-loop", "1", "-framerate", fmt.Sprintf("%d", opt.FPS))
		} else {
			needLoop := false
			for _, it := range audioItems {
				if it.inputIdx == i && it.loopInput {
					needLoop = true
					break
				}
			}
			if needLoop {
				inputArgs = append(inputArgs, "-stream_loop", "-1")
			}
		}
		inputArgs = append(inputArgs, "-i", src)
	}

	// 主视频轨逐片段基础链
	chain := make([]string, 0, len(clips)*4+len(pipItems)*2+16)
	durations := make([]float64, len(clips))
	for i := range clips {
		clip := &clips[i]
		src := assetFiles[clipAssetKey(clip)]
		trimIn, srcDur, tlDur := clipTiming(clip)
		durations[i] = tlDur

		base := videoBaseFilters(clip, src, trimIn, srcDur, tlDur)
		base = append(base, fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d", opt.Width, opt.Height, opt.Width, opt.Height))
		if eqStr := buildEqFilter(clip.Brightness, clip.Contrast); eqStr != "" {
			base = append(base, eqStr)
		}
		base = append(base, animFilters(clip, tlDur)...)
		base = append(base, fmt.Sprintf("fps=%d", opt.FPS), "settb=AVTB")

		if needsCanvasTransform(clip) {
			// 主轨变换（缩放/位移/旋转）通过叠到黑色画布实现
			chain = append(chain, fmt.Sprintf("color=c=black:s=%dx%d:r=%d:d=%.3f,settb=AVTB,format=yuv420p[cvbg%d]",
				opt.Width, opt.Height, opt.FPS, tlDur, i))
			layer := videoBaseFilters(clip, src, trimIn, srcDur, tlDur)
			layer = append(layer, fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d", opt.Width, opt.Height, opt.Width, opt.Height))
			if eqStr := buildEqFilter(clip.Brightness, clip.Contrast); eqStr != "" {
				layer = append(layer, eqStr)
			}
			layer = append(layer, animFilters(clip, tlDur)...)
			sFactor := clip.ParamFloat("scale", 100) / 100.0
			if sFactor < 0.1 {
				sFactor = 0.1
			}
			layer = append(layer, fmt.Sprintf("scale=trunc(iw*%.4f/2)*2:trunc(ih*%.4f/2)*2", sFactor, sFactor), "format=argb")
			if rot := clip.ParamFloat("rotate", 0); math.Abs(rot) > 0.01 {
				layer = append(layer, fmt.Sprintf("rotate=%.5f:fillcolor=none:ow=iw:oh=ih", rot*math.Pi/180.0))
			}
			layer = append(layer, fmt.Sprintf("fps=%d", opt.FPS), "settb=AVTB")
			chain = append(chain, fmt.Sprintf("[%d:v]%s[cvfg%d]", inputIdx[clipAssetKey(clip)], strings.Join(layer, ","), i))
			px := clip.ParamFloat("posX", 0)
			py := clip.ParamFloat("posY", 0)
			chain = append(chain, fmt.Sprintf("[cvbg%d][cvfg%d]overlay=x=(W-w)/2+%.1f:y=(H-h)/2+%.1f:eof_action=pass:shortest=1[cvout%d]", i, i, px, py, i))
			chain = append(chain, fmt.Sprintf("[cvout%d]trim=duration=%.4f,setpts=PTS-STARTPTS,settb=AVTB,format=yuv420p[v%d]", i, tlDur, i))
			continue
		}

		chain = append(chain, fmt.Sprintf("[%d:v]%s,format=yuv420p[v%d]", inputIdx[clipAssetKey(clip)], strings.Join(base, ","), i))
	}

	// 主视频组装：concat 硬切、xfade 转场、混合边界、轨道空隙补黑场
	curLabel := "v0"
	curLen := durations[0]
	for i := 1; i < len(clips); i++ {
		gap := clips[i].Start - clips[i-1].End
		if gap > 0.05 {
			gapLabel := fmt.Sprintf("gap%d", i)
			outLabel := fmt.Sprintf("gcat%d", i)
			chain = append(chain, fmt.Sprintf("color=c=black:s=%dx%d:r=%d:d=%.3f,settb=AVTB,format=yuv420p[%s]",
				opt.Width, opt.Height, opt.FPS, gap, gapLabel))
			chain = append(chain, fmt.Sprintf("[%s][%s]concat=n=2:v=1:a=0[%s]", curLabel, gapLabel, outLabel))
			curLabel = outLabel
			curLen += gap
		}

		transName := normalizeTransition(clips[i-1].Transition)
		outLabel := fmt.Sprintf("mcat%d", i)
		if transName != "" && curLen > 0.3 && durations[i] > 0.3 {
			ov := math.Min(0.4, math.Min(curLen*0.4, durations[i]*0.4))
			offset := math.Max(0, curLen-ov)
			chain = append(chain, fmt.Sprintf("[%s][v%d]xfade=transition=%s:duration=%.3f:offset=%.3f[%s]",
				curLabel, i, transName, ov, offset, outLabel))
			curLabel = outLabel
			curLen = offset + durations[i]
		} else {
			chain = append(chain, fmt.Sprintf("[%s][v%d]concat=n=2:v=1:a=0[%s]", curLabel, i, outLabel))
			curLabel = outLabel
			curLen += durations[i]
		}
	}
	totalDuration := curLen
	if totalDuration <= 0 {
		return nil, fmt.Errorf("non-positive total video duration")
	}

	// 画中画叠加
	for k := range pipItems {
		p := &pipItems[k]
		clip := &p.clip
		key := clipAssetKey(clip)
		if clip.Start >= totalDuration-0.01 {
			continue
		}
		trimIn, srcDur, tlDur := clipTiming(clip)
		endT := math.Min(totalDuration, clip.Start+tlDur)

		baseW := int(math.Round(float64(opt.Width) * 0.24))
		if baseW%2 != 0 {
			baseW++
		}
		baseH := int(math.Round(float64(baseW) * 9.0 / 16.0))
		if baseH%2 != 0 {
			baseH++
		}
		pScale := clip.ParamFloat("scale", 100) / 100.0
		if pScale < 0.1 {
			pScale = 0.1
		}
		pw := int(math.Round(float64(baseW) * pScale))
		ph := int(math.Round(float64(baseH) * pScale))
		if pw < 16 {
			pw = 16
		}
		if ph < 16 {
			ph = 16
		}

		filters := videoBaseFilters(clip, assetFiles[key], trimIn, srcDur, tlDur)
		filters = append(filters, fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d", pw, ph, pw, ph))
		if eqStr := buildEqFilter(clip.Brightness, clip.Contrast); eqStr != "" {
			filters = append(filters, eqStr)
		}
		filters = append(filters, fmt.Sprintf("fps=%d", opt.FPS), "settb=AVTB")
		if clip.ParamBool("cutout", false) || clip.ParamFloat("cutout", 0) != 0 {
			cutColor := sanitizeHexColor(strings.TrimPrefix(clip.ParamString("cutoutColor", "00FF00"), "#"), "00FF00")
			filters = append(filters, fmt.Sprintf("chromakey=0x%s:similarity=0.18:blend=0.05", cutColor))
		} else {
			filters = append(filters, "format=rgba")
		}
		if rot := clip.ParamFloat("rotate", 0); math.Abs(rot) > 0.01 {
			filters = append(filters, fmt.Sprintf("rotate=%.5f:c=none", rot*math.Pi/180.0))
		}
		if op := clip.ParamFloat("opacity", 100) / 100.0; op < 0.999 {
			if op < 0 {
				op = 0
			}
			filters = append(filters, fmt.Sprintf("colorchannelmixer=aa=%.3f", op))
		}
		filters = append(filters, "format=yuva420p", fmt.Sprintf("setpts=PTS-STARTPTS+%.4f/TB", clip.Start))
		pipLabel := fmt.Sprintf("pip%d", k)
		chain = append(chain, fmt.Sprintf("[%d:v]%s[%s]", inputIdx[key], strings.Join(filters, ","), pipLabel))

		xPos := float64(opt.Width) - float64(pw) - float64(opt.Width)*0.06
		yPos := float64(opt.Height) * 0.12
		if p.itemIndex%2 != 0 {
			xPos = float64(opt.Width) * 0.06
			yPos = float64(opt.Height) * 0.14
		}
		xPos += clip.ParamFloat("posX", 0)
		yPos += clip.ParamFloat("posY", 0)
		outLabel := fmt.Sprintf("ov%d", k)
		chain = append(chain, fmt.Sprintf("[%s][%s]overlay=x=%.1f:y=%.1f:eof_action=pass:repeatlast=0:enable='between(t,%.3f,%.3f)'[%s]",
			curLabel, pipLabel, xPos, yPos, clip.Start, endT, outLabel))
		curLabel = outLabel
	}

	// 字幕（带样式 ASS 烧录）
	subtitleFile := ""
	captions := collectCaptions(dsl)
	if len(captions) > 0 {
		subtitleFile = filepath.Join(opt.WorkDir, "subtitles.ass")
		chain = append(chain, fmt.Sprintf("[%s]subtitles='%s'[vsub]", curLabel, escapeFilterPath(subtitleFile)))
		curLabel = "vsub"
	}
	chain = append(chain, fmt.Sprintf("[%s]trim=duration=%.4f,setpts=PTS-STARTPTS,format=yuv420p[vfinal]", curLabel, totalDuration))
	videoMap := []string{"-map", "[vfinal]"}

	// 音频混音
	audioLabels := []string{"[asilent]"}
	chain = append(chain, fmt.Sprintf("anullsrc=channel_layout=stereo:sample_rate=48000,atrim=duration=%.4f,aformat=sample_fmts=fltp[asilent]", totalDuration))

	appendClipAudio := func(c *ai.DSLClip, srcPath string, startSec float64) {
		key := clipAssetKey(c)
		if isImageFile(srcPath) || !assetHasAudio(c, key, opt.AssetAudio) {
			return
		}
		trimIn, _, tlDur := clipTiming(c)
		speed := c.Speed
		if speed <= 0 {
			speed = 1
		}
		vol := 1.0
		if c.Volume != nil {
			vol = *c.Volume
		}
		if vol < 0 {
			vol = 0
		}
		f := []string{
			fmt.Sprintf("atrim=start=%.4f:duration=%.4f", trimIn, tlDur*speed),
			"asetpts=PTS-STARTPTS",
		}
		if math.Abs(speed-1) > 0.001 {
			if c.ParamBool("pitch", true) {
				f = append(f, atempoChain(speed)...)
			} else {
				f = append(f, fmt.Sprintf("asetrate=%d,aresample=48000", int(math.Round(48000*speed))))
			}
		}
		f = append(f, fmt.Sprintf("volume=%.3f", vol))
		if c.ParamBool("denoise", false) {
			f = append(f, "afftdn=nf=-25")
		}
		f = append(f, "aresample=48000", "aformat=sample_fmts=fltp:channel_layouts=stereo")
		startMs := int(math.Round(math.Max(0, startSec) * 1000))
		if startMs > 0 {
			f = append(f, fmt.Sprintf("adelay=%d:all=1", startMs))
		}
		lbl := fmt.Sprintf("a%d", len(audioLabels))
		chain = append(chain, fmt.Sprintf("[%d:a]%s[%s]", inputIdx[key], strings.Join(f, ","), lbl))
		audioLabels = append(audioLabels, "["+lbl+"]")
	}

	for i := range clips {
		appendClipAudio(&clips[i], assetFiles[clipAssetKey(&clips[i])], clips[i].Start)
	}
	for k := range pipItems {
		p := &pipItems[k]
		appendClipAudio(&p.clip, assetFiles[clipAssetKey(&p.clip)], p.clip.Start)
	}
	for _, item := range audioItems {
		c := item.clip
		speed := c.Speed
		if speed <= 0 {
			speed = 1
		}
		tlDur := c.End - c.Start
		trimIn := c.TrimIn
		if trimIn < 0 {
			trimIn = 0
		}
		vol := 0.4
		if c.Volume != nil {
			vol = *c.Volume
		}
		f := []string{
			fmt.Sprintf("atrim=start=%.4f:duration=%.4f", trimIn, tlDur*speed),
			"asetpts=PTS-STARTPTS",
		}
		if math.Abs(speed-1) > 0.001 {
			f = append(f, atempoChain(speed)...)
		}
		f = append(f, fmt.Sprintf("volume=%.3f", vol), "aresample=48000", "aformat=sample_fmts=fltp:channel_layouts=stereo")
		startMs := int(math.Round(math.Max(0, c.Start) * 1000))
		if startMs > 0 {
			f = append(f, fmt.Sprintf("adelay=%d:all=1", startMs))
		}
		lbl := fmt.Sprintf("a%d", len(audioLabels))
		chain = append(chain, fmt.Sprintf("[%d:a]%s[%s]", item.inputIdx, strings.Join(f, ","), lbl))
		audioLabels = append(audioLabels, "["+lbl+"]")
	}

	// 混音后做 EBU R128 响度归一（默认 -14 LUFS，适合短视频平台），再用限幅防止真峰值削波。
	loudnorm := "loudnorm=I=-14:TP=-1.5:LRA=11"
	if opt.TargetLUFS != 0 {
		loudnorm = fmt.Sprintf("loudnorm=I=%.1f:TP=-1.5:LRA=11", opt.TargetLUFS)
	}
	if opt.DisableLoudnorm {
		loudnorm = "anull"
	}
	chain = append(chain, fmt.Sprintf("%samix=inputs=%d:duration=longest:normalize=0:dropout_transition=0,%s,alimiter=limit=0.95,atrim=duration=%.4f,asetpts=PTS-STARTPTS[aout]",
		strings.Join(audioLabels, ""), len(audioLabels), loudnorm, totalDuration))

	args := append(inputArgs, "-filter_complex", strings.Join(chain, ";"))
	args = append(args, videoMap...)
	args = append(args, "-map", "[aout]")
	args = append(args, "-t", fmt.Sprintf("%.4f", totalDuration))
	args = append(args, encoderArgs(opt, meta.ext)...)
	args = append(args, opt.Output)

	plan := &Plan{
		Steps:         []Step{{Desc: "render timeline", Args: args}},
		Output:        opt.Output,
		Subtitles:     ASS(captions, opt.Width, opt.Height),
		Extension:     meta.ext,
		ContentType:   meta.contentType,
		TotalDuration: totalDuration,
	}
	if subtitleFile != "" {
		plan.SubtitleFile = subtitleFile
	}
	return plan, nil
}

type pipItem struct {
	clip      ai.DSLClip
	itemIndex int
}

func encoderArgs(opt Options, ext string) []string {
	crfDefault := 20
	switch strings.ToLower(opt.Quality) {
	case "high":
		crfDefault = 18
	case "low":
		crfDefault = 26
	}
	switch ext {
	case ".webm":
		crf := crfDefault + 10
		if crf > 50 {
			crf = 50
		}
		return []string{
			"-c:v", "libvpx-vp9", "-crf", fmt.Sprintf("%d", crf), "-b:v", "0",
			"-row-mt", "1", "-cpu-used", "4", "-pix_fmt", "yuv420p", "-r", fmt.Sprintf("%d", opt.FPS),
			"-c:a", "libopus", "-b:a", "128k",
		}
	case ".mov":
		crf := crfDefault - 2
		if crf < 12 {
			crf = 12
		}
		return []string{
			"-c:v", "libx264", "-crf", fmt.Sprintf("%d", crf), "-preset", "veryfast",
			"-pix_fmt", "yuv420p", "-r", fmt.Sprintf("%d", opt.FPS),
			"-c:a", "aac", "-b:a", "256k",
		}
	default:
		return []string{
			"-c:v", "libx264", "-crf", fmt.Sprintf("%d", crfDefault), "-preset", "veryfast",
			"-pix_fmt", "yuv420p", "-r", fmt.Sprintf("%d", opt.FPS),
			"-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart",
		}
	}
}

func videoBaseFilters(c *ai.DSLClip, srcPath string, trimIn, srcDur, tlDur float64) []string {
	speed := c.Speed
	if speed <= 0 {
		speed = 1
	}
	var f []string
	if isImageFile(srcPath) {
		f = append(f, fmt.Sprintf("trim=duration=%.4f", tlDur))
	} else {
		f = append(f, fmt.Sprintf("trim=start=%.4f:end=%.4f", trimIn, trimIn+srcDur))
	}
	f = append(f, fmt.Sprintf("setpts=%.6f*(PTS-STARTPTS)", 1.0/speed), "settb=AVTB")
	if c.ParamBool("interp", false) && !isImageFile(srcPath) {
		// 运动补偿光流补帧：在变速后的 PTS 上补齐中间帧（剪映“光流法补帧”）
		f = append(f, "minterpolate=fps=30:mi_mode=mci:mc_mode=aobmc:me_mode=bidir:vsbmc=1")
	}
	return f
}

func needsCanvasTransform(c *ai.DSLClip) bool {
	return c.ParamFloat("scale", 100) != 100 || c.ParamFloat("rotate", 0) != 0 ||
		c.ParamFloat("posX", 0) != 0 || c.ParamFloat("posY", 0) != 0
}

func animFilters(c *ai.DSLClip, tlDur float64) []string {
	var out []string
	inName := strings.ToLower(strings.TrimSpace(c.ParamString("animIn", "none")))
	outName := strings.ToLower(strings.TrimSpace(c.ParamString("animOut", "none")))
	fadeIn := isFadeAnim(inName)
	fadeOut := isFadeAnim(outName)
	d := 0.35
	if tlDur*0.4 < d {
		d = tlDur * 0.4
	}
	if fadeIn && d > 0.05 {
		out = append(out, fmt.Sprintf("fade=t=in:st=0:d=%.3f", d))
	}
	if fadeOut && d > 0.05 && tlDur > d {
		out = append(out, fmt.Sprintf("fade=t=out:st=%.3f:d=%.3f", tlDur-d, d))
	}
	return out
}

func isFadeAnim(v string) bool {
	if v == "" || v == "none" || v == "无" {
		return false
	}
	return strings.Contains(v, "fade") || strings.Contains(v, "淡入") || strings.Contains(v, "zoom") ||
		strings.Contains(v, "渐显") || strings.Contains(v, "rise") || strings.Contains(v, "上浮")
}

func normalizeTransition(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "", "none", "cut", "硬切", "硬切卡点":
		return ""
	case "叠化":
		return "fade"
	case "闪白":
		return "fadewhite"
	case "闪黑":
		return "fadeblack"
	case "推近":
		return "circleopen"
	case "擦除":
		return "wipeleft"
	case "溶解":
		return "dissolve"
	}
	if xfadeTransitions[v] {
		return v
	}
	return ""
}

func clipTiming(c *ai.DSLClip) (trimIn, srcDur, tlDur float64) {
	trimIn = c.TrimIn
	if trimIn < 0 {
		trimIn = 0
	}
	tlDur = c.End - c.Start
	if tlDur <= 0 {
		tlDur = 1
	}
	speed := c.Speed
	if speed <= 0 {
		speed = 1
	}
	srcDur = tlDur * speed
	if srcDur <= 0 {
		srcDur = tlDur
	}
	return trimIn, srcDur, tlDur
}

func atempoChain(speed float64) []string {
	if speed <= 0 {
		speed = 1
	}
	out := []string{}
	for speed < 0.5 {
		out = append(out, "atempo=0.5000")
		speed /= 0.5
	}
	for speed > 100 {
		out = append(out, "atempo=100.0000")
		speed /= 100
	}
	out = append(out, fmt.Sprintf("atempo=%.4f", speed))
	return out
}

func assetHasAudio(c *ai.DSLClip, key string, audioMap map[string]bool) bool {
	if audioMap != nil {
		if v, ok := audioMap[key]; ok {
			return v
		}
	}
	return !isImageFile(key)
}

func isImageFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".bmp", ".gif":
		return true
	}
	return false
}

func isAudioFileExt(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".mp3", ".wav", ".m4a", ".aac", ".ogg", ".flac":
		return true
	}
	return false
}

func sanitizeHexColor(s, fallback string) string {
	if len(s) != 6 {
		return fallback
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return fallback
		}
	}
	return strings.ToUpper(s)
}

// Caption 字幕条目（按出现顺序）。
type Caption struct {
	Start    float64
	End      float64
	Text     string
	Font     string
	Size     int
	Color    string // #RRGGBB
	Position string // top | center | bottom（默认 bottom）
}

// SRT 渲染 SRT 内容（保留导出供外部调用）。
func SRT(captions []Caption) string {
	if len(captions) == 0 {
		return ""
	}
	var sb strings.Builder
	for i, c := range captions {
		sb.WriteString(fmt.Sprintf("%d\n%s --> %s\n%s\n\n",
			i+1, srtTime(c.Start), srtTime(c.End), srtText(c.Text)))
	}
	return sb.String()
}

// ASS 生成带样式（字号、颜色、顶部/居中/底部位置）的 Advanced SubStation Alpha 字幕内容。
func ASS(captions []Caption, width, height int) string {
	if len(captions) == 0 {
		return ""
	}
	if width <= 0 {
		width = 1080
	}
	if height <= 0 {
		height = 1920
	}
	defSize := int(math.Round(float64(height) * 0.05))
	if defSize < 24 {
		defSize = 24
	}
	if defSize > 96 {
		defSize = 96
	}
	marginV := int(math.Round(float64(height) * 0.06))
	var sb strings.Builder
	sb.WriteString("[Script Info]\nScriptType: v4.00+\n")
	fmt.Fprintf(&sb, "PlayResX: %d\nPlayResY: %d\nWrapStyle: 2\nScaledBorderAndShadow: yes\n\n", width, height)
	sb.WriteString("[V4+ Styles]\n")
	sb.WriteString("Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")
	fmt.Fprintf(&sb, "Style: Default,Noto Sans CJK SC,%d,&H00FFFFFF,&H000000FF,&H00101010,&H80000000,-1,0,0,0,100,100,0,0,1,2.5,0.5,2,40,40,%d,1\n\n", defSize, marginV)
	sb.WriteString("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")
	for _, c := range captions {
		text := assEscape(c.Text)
		if text == "" {
			continue
		}
		tags := ""
		switch c.Position {
		case "top":
			tags += fmt.Sprintf("\\an8\\pos(%d,%d)", width/2, int(float64(height)*0.1))
		case "center":
			tags += fmt.Sprintf("\\an5\\pos(%d,%d)", width/2, height/2)
		}
		if c.Size > 0 {
			tags += fmt.Sprintf("\\fs%d", c.Size)
		}
		if assColor := assColorHex(c.Color); assColor != "" {
			tags += "\\c" + assColor + "&"
		}
		if tags != "" {
			text = "{" + tags + "}" + text
		}
		fmt.Fprintf(&sb, "Dialogue: 0,%s,%s,Default,,0,0,0,,%s\n", assTime(c.Start), assTime(c.End), text)
	}
	return sb.String()
}

func assTime(t float64) string {
	if t < 0 {
		t = 0
	}
	cs := int(math.Round(t * 100))
	return fmt.Sprintf("%d:%02d:%02d.%02d", cs/360000, (cs/6000)%60, (cs/100)%60, cs%100)
}

func assEscape(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ReplaceAll(text, "{", "(")
	text = strings.ReplaceAll(text, "}", ")")
	text = strings.ReplaceAll(text, "\n", "\\N")
	return strings.TrimSpace(text)
}

func assColorHex(hexStr string) string {
	s := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(s) != 6 || sanitizeHexColor(s, "") == "" {
		return ""
	}
	r, g, b := strings.ToLower(s[0:2]), strings.ToLower(s[2:4]), strings.ToLower(s[4:6])
	return "&H" + b + g + r
}

func srtText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", " ")
	return strings.ReplaceAll(text, "\n", " ")
}

func srtTime(t float64) string {
	ms := int(t * 1000)
	return fmt.Sprintf("%02d:%02d:%02d,%03d", ms/3600000, (ms/60000)%60, (ms/1000)%60, ms%1000)
}

func collectCaptions(dsl *ai.DSLTimeline) []Caption {
	captions := make([]Caption, 0, 8)
	for ti := range dsl.Tracks {
		if dsl.Tracks[ti].Type != "text" {
			continue
		}
		for _, clip := range dsl.Tracks[ti].Clips {
			if clip.Text == "" {
				continue
			}
			c := Caption{Start: clip.Start, End: clip.End, Text: clip.Text}
			if clip.Style != nil {
				if v, ok := clip.Style["size"].(float64); ok && v > 0 {
					c.Size = int(v)
				}
				if v, ok := clip.Style["fontSize"].(float64); ok && v > 0 {
					c.Size = int(v)
				}
				if v, ok := clip.Style["color"].(string); ok {
					c.Color = v
				}
				if v, ok := clip.Style["position"].(string); ok {
					c.Position = v
				}
				if v, ok := clip.Style["font"].(string); ok {
					c.Font = v
				}
			}
			captions = append(captions, c)
		}
	}
	sort.Slice(captions, func(i, j int) bool { return captions[i].Start < captions[j].Start })
	return captions
}

// firstVideoTrack 选择主视频轨：优先带非空片段的 v1-main；否则取时间轴总时长最长的非空视频轨。
func firstVideoTrack(dsl *ai.DSLTimeline) *ai.DSLTrack {
	var best *ai.DSLTrack
	var bestDur float64
	for ti := range dsl.Tracks {
		t := &dsl.Tracks[ti]
		if t.Type != "video" || len(t.Clips) == 0 {
			continue
		}
		var sum float64
		for _, c := range t.Clips {
			sum += c.End - c.Start
		}
		if t.ID == "v1-main" {
			return t
		}
		if best == nil || sum > bestDur {
			best, bestDur = t, sum
		}
	}
	return best
}

// buildEqFilter 把前端亮度/对比度（百分比偏移，0 为中性）换算为 FFmpeg eq 滤镜量纲。
func buildEqFilter(brightness, contrast *float64) string {
	if brightness == nil && contrast == nil {
		return ""
	}
	parts := []string{"eq"}
	if brightness != nil {
		b := *brightness
		if math.Abs(b) > 1 {
			b = b / 100.0
		}
		if b < -1 {
			b = -1
		} else if b > 1 {
			b = 1
		}
		parts = append(parts, fmt.Sprintf("brightness=%.3f", b))
	}
	if contrast != nil {
		c := *contrast
		if c < 0 || c > 10 {
			c = 1 + c/100.0
		}
		if c < 0.01 {
			c = 0.01
		} else if c > 10 {
			c = 10
		}
		parts = append(parts, fmt.Sprintf("contrast=%.3f", c))
	}
	if len(parts) == 1 {
		return ""
	}
	return parts[0] + "=" + strings.Join(parts[1:], ":")
}

func clipAssetKey(clip *ai.DSLClip) string {
	switch v := clip.AssetID.(type) {
	case string:
		return v
	case float64:
		return fmt.Sprintf("%d", int64(v))
	default:
		return ""
	}
}

func escapeFilterPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.ReplaceAll(p, ":", "\\:")
	p = strings.ReplaceAll(p, "'", "\\'")
	return p
}
