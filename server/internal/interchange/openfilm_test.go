package interchange

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weaveclip/server/internal/ai"
)

const sampleFilm = `<!doctype html>
<html>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=1280, height=720">
<style>.title { font-family: sans-serif }</style>
</head>
<body>
<section id="v1">
  <video id="clip-1" src="media/a.mp4#t=1.5,4.5" at="0" speed="2" volume="0.5"
         style="left: 100px; top: 50px; width: 640px; height: 360px; rotate: 10deg; opacity: 0.8; border-radius: 12px"
         overrides='[{"fade":[0.5,0.8]}]'></video>
  <img id="img-1" src="media/cover.png#t=0,2" at="2.5" data-sound-role="none"></img>
  <video id="disabled-1" src="media/b.mp4#t=0,1" at="10" disabled></video>
</section>
<section id="v2" hidden>
  <video id="clip-hidden" src="media/c.mp4#t=0,3" at="0"></video>
</section>
<section id="a1" muted>
  <audio id="bgm" src="media/bgm.mp3#t=0,9.5" at="0.25" volume="0.3"></audio>
  <iframe id="page-1" src="pages/intro.html#t=0,2" at="0"></iframe>
</section>
<section>
  <track kind="captions" src="subtitles/zh.vtt" srclang="zh" label="中文字幕">
</section>
</body>
</html>`

const sampleVTT = `WEBVTT

STYLE
::cue {
  color: #ffffff;
  font-size: 48px;
}

NOTE made by weave

1
00:00:00.500 --> 00:00:02.000 line:10%
Hello <c.highlight>world</c>

00:00:02.000 --> 00:00:03.500
Second line
continued
`

func TestParseOpenFilm_SpecSample(t *testing.T) {
	res, err := ParseOpenFilm([]byte(sampleFilm))
	require.NoError(t, err)
	doc := res.Doc
	assert.Equal(t, 1280, doc.Width)
	assert.Equal(t, 720, doc.Height)
	assert.Contains(t, doc.Style, ".title")
	require.Len(t, doc.Tracks, 4)

	v1 := doc.Tracks[0]
	assert.Equal(t, "v1", v1.ID)
	require.Len(t, v1.Clips, 3)
	c := v1.Clips[0]
	assert.Equal(t, ClipVideo, c.Kind)
	assert.Equal(t, "clip-1", c.ID)
	assert.Equal(t, "media/a.mp4", c.Src)
	assert.True(t, c.HasFragment)
	assert.True(t, c.HasOut)
	assert.InDelta(t, 1.5, c.In, 1e-9)
	assert.InDelta(t, 4.5, c.Out, 1e-9)
	assert.InDelta(t, 2.0, c.Speed, 1e-9)
	require.NotNil(t, c.Volume)
	assert.InDelta(t, 0.5, *c.Volume, 1e-9)
	assert.Equal(t, "640px", c.Style["width"])
	assert.Equal(t, "12px", c.Style["border-radius"])
	require.NotNil(t, c.Fades)
	assert.InDelta(t, 0.5, c.Fades.In, 1e-9)
	assert.InDelta(t, 0.8, c.Fades.Out, 1e-9)
	dur, ok := c.Duration(100)
	require.True(t, ok)
	assert.InDelta(t, 1.5, dur, 1e-9) // (4.5-1.5)/2

	img := v1.Clips[1]
	assert.Equal(t, ClipImage, img.Kind)
	assert.Equal(t, "media/cover.png", img.Src)
	dur, ok = img.Duration(0)
	require.True(t, ok)
	assert.InDelta(t, 2.0, dur, 1e-9)
	assert.True(t, v1.Clips[2].Disabled)

	assert.True(t, doc.Tracks[1].Hidden)
	a1 := doc.Tracks[2]
	assert.True(t, a1.Muted)
	assert.Equal(t, ClipAudio, a1.Clips[0].Kind)
	assert.Equal(t, ClipPage, a1.Clips[1].Kind)
	assert.True(t, a1.Clips[1].HasFragment)

	require.Len(t, doc.Captions, 1)
	assert.Equal(t, "captions", doc.Captions[0].Kind)
	assert.Equal(t, "subtitles/zh.vtt", doc.Captions[0].Src)
	assert.Equal(t, "中文字幕", doc.Captions[0].Label)
}

func TestParseOpenFilm_RejectsRemoteSrc(t *testing.T) {
	res, err := ParseOpenFilm([]byte(`<html><head><meta name="viewport" content="width=10, height=10"></head><body><section>
<video id="remote" src="https://evil.example/x.mp4#t=0,1" at="0"></video></section></body></html>`))
	require.NoError(t, err)
	// 远程/绝对路径素材不能进入项目：片段标记为禁用并告警
	require.Len(t, res.Doc.Tracks, 1)
	assert.True(t, res.Doc.Tracks[0].Clips[0].Disabled)
	assert.Contains(t, strings.Join(res.Warnings, "\n"), "remote sources are not supported")
}

func TestParseWebVTT(t *testing.T) {
	cues, err := ParseWebVTT([]byte(sampleVTT))
	require.NoError(t, err)
	require.Len(t, cues, 2)
	assert.InDelta(t, 0.5, cues[0].Start, 1e-9)
	assert.InDelta(t, 2.0, cues[0].End, 1e-9)
	assert.Equal(t, "Hello world", cues[0].Text)
	assert.Equal(t, "10%", cues[0].Line)
	assert.Equal(t, "Second line\ncontinued", cues[1].Text)
	assert.Equal(t, "", cues[1].Line)

	out := string(RenderWebVTT(cues, "::cue {\n  color: #ffffff;\n  font-size: 48px;\n}"))
	assert.True(t, strings.HasPrefix(out, "WEBVTT\n"))
	assert.Contains(t, out, "STYLE\n::cue")
	assert.Contains(t, out, "00:00:00.500 --> 00:00:02.000 line:10%")
	assert.Contains(t, out, "Second line\ncontinued")
	// 重新解析得到同样的 cue
	again, err := ParseWebVTT([]byte(out))
	require.NoError(t, err)
	assert.Equal(t, cues, again)
}

func TestImportOpenFilm(t *testing.T) {
	parsed, err := ParseOpenFilm([]byte(sampleFilm))
	require.NoError(t, err)
	assets := map[string]AssetInfo{
		"media/a.mp4":     {ID: "1", Duration: 30, Width: 1280, Height: 720},
		"media/cover.png": {ID: "2", Width: 1920, Height: 1080},
		"media/bgm.mp3":   {ID: "3", Duration: 200},
	}
	res, err := ImportOpenFilm(parsed.Doc, ImportOptions{
		ResolveAsset: func(src string) (AssetInfo, bool) {
			a, ok := assets[src]
			return a, ok
		},
		ResolveCaption: func(src string) ([]byte, bool) {
			if src == "subtitles/zh.vtt" {
				return []byte(sampleVTT), true
			}
			return nil, false
		},
	})
	require.NoError(t, err)
	tl := res.Timeline
	require.NoError(t, tl.ValidateStructure())
	assert.Equal(t, 30, tl.FPS)
	assert.Equal(t, 1280, tl.Canvas.Width)

	// 视频轨：clip-1 + img-1（disabled 跳过）
	var video *ai.DSLTrack
	var audio *ai.DSLTrack
	var text *ai.DSLTrack
	for i := range tl.Tracks {
		switch tl.Tracks[i].Type {
		case "video":
			video = &tl.Tracks[i]
		case "audio":
			audio = &tl.Tracks[i]
		case "text":
			text = &tl.Tracks[i]
		}
	}
	require.NotNil(t, video)
	require.Len(t, video.Clips, 2)
	c := video.Clips[0]
	assert.Equal(t, "clip-1", c.ID)
	assert.Equal(t, "1", c.AssetID)
	assert.Equal(t, "video", c.Type)
	assert.InDelta(t, 0, c.Start, 1e-9)
	assert.InDelta(t, 1.5, c.End, 1e-9)
	assert.InDelta(t, 1.5, c.TrimIn, 1e-9)
	assert.InDelta(t, 4.5, c.TrimOut, 1e-9)
	assert.InDelta(t, 2.0, c.Speed, 1e-9)
	require.NotNil(t, c.Volume)
	assert.InDelta(t, 0.5, *c.Volume, 1e-9)
	// 640px 宽 / 1280 素材宽 → 50%；盒子中心 (420, 230) 相对舞台中心 (640,360) → (-220,-130)
	assert.InDelta(t, 50, c.Params["scale"], 1e-9)
	assert.InDelta(t, -220, c.Params["posX"], 1e-9)
	assert.InDelta(t, -130, c.Params["posY"], 1e-9)
	assert.InDelta(t, 10, c.Params["rotate"], 1e-9)
	assert.InDelta(t, 80, c.Params["opacity"], 1e-9)
	assert.Equal(t, "fade", c.Params["animIn"])
	assert.Equal(t, "fade", c.Params["animOut"])
	img := video.Clips[1]
	assert.Equal(t, "image", img.Type)
	assert.InDelta(t, 2.5, img.Start, 1e-9)
	assert.InDelta(t, 4.5, img.End, 1e-9)

	require.NotNil(t, audio)
	require.Len(t, audio.Clips, 1)
	assert.Equal(t, "audio", audio.Clips[0].Type)
	require.NotNil(t, audio.Clips[0].Volume)
	assert.InDelta(t, 0, *audio.Clips[0].Volume, 1e-9) // section muted
	assert.InDelta(t, 9.75, audio.Clips[0].End, 1e-9)
	assert.InDelta(t, 9.75, tl.Duration, 1e-9)

	require.NotNil(t, text)
	require.Len(t, text.Clips, 2)
	assert.Equal(t, "Hello world", text.Clips[0].Text)
	assert.Equal(t, "top", text.Clips[0].Style["position"])
	assert.Equal(t, "bottom", text.Clips[1].Style["position"])

	// 无法对应的特性必须以告警报告，而不是悄悄丢弃
	joined := strings.Join(res.Warnings, "\n")
	assert.Contains(t, joined, "border-radius")
	assert.Contains(t, joined, "disabled")
	assert.Contains(t, joined, "hidden")
	assert.Contains(t, joined, "approximated by WeaveClip's fixed")
	assert.Equal(t, 5, res.ImportedClips)
	// 页面片段（iframe）由解析层告警、导入层跳过
	assert.Contains(t, strings.Join(parsed.Warnings, "\n"), "web pages cannot be rendered")
}

func TestImportOpenFilm_MissingAssetIsSkipped(t *testing.T) {
	parsed, err := ParseOpenFilm([]byte(sampleFilm))
	require.NoError(t, err)
	_, err = ImportOpenFilm(parsed.Doc, ImportOptions{ResolveAsset: func(string) (AssetInfo, bool) { return AssetInfo{}, false }})
	require.Error(t, err) // 没有任何可播放片段
	assert.Contains(t, err.Error(), "no playable clips")
}

func TestExportOpenFilm_RoundTrip(t *testing.T) {
	vol := 0.5
	bri := 20.0
	tl := &ai.DSLTimeline{
		Version: "1.0", FPS: 30, Duration: 6, Canvas: ai.DSLCanvas{Width: 1280, Height: 720},
		Tracks: []ai.DSLTrack{
			{ID: "v1", Type: "video", Clips: []ai.DSLClip{
				{ID: "c1", AssetID: "1", Type: "video", Start: 0, End: 3, TrimIn: 1, TrimOut: 4, Speed: 1, Volume: &vol,
					Brightness: &bri, EffectType: "vivid", Transition: "fade",
					Params: map[string]any{"scale": 50, "posX": -220, "posY": -130, "rotate": 10, "opacity": 80, "animIn": "rise"}},
				{ID: "c2", AssetID: "2", Type: "image", Start: 3, End: 5, Params: map[string]any{"animIn": "fade", "animOut": "zoom"}},
			}},
			{ID: "a1", Type: "audio", Clips: []ai.DSLClip{
				{ID: "bgm", AssetID: "3", Type: "audio", Start: 0, End: 5, TrimIn: 0, Volume: &vol},
			}},
			{ID: "t1", Type: "text", Name: "字幕", Clips: []ai.DSLClip{
				{ID: "cue1", Type: "text", Start: 0.5, End: 2, Text: "Hello world", Style: map[string]any{"position": "top", "color": "#ffffff", "size": 48.0}},
				{ID: "cue2", Type: "text", Start: 2, End: 3.5, Text: "Second"},
			}},
		},
	}
	src := map[any]string{"1": "assets/1-a.mp4", "2": "assets/2-cover.png", "3": "assets/3-bgm.mp3"}
	res, err := ExportOpenFilm(tl, ExportOptions{AssetSrc: func(id any) string {
		if s, ok := src[id.(string)]; ok {
			return s
		}
		return ""
	}})
	require.NoError(t, err)
	film := string(res.Bundle.FilmHTML)
	assert.Contains(t, film, `<meta name="viewport" content="width=1280, height=720">`)
	assert.Contains(t, film, "@keyframes weave-rise-in")
	assert.Contains(t, film, `src="assets/1-a.mp4#t=1.000,4.000"`)
	assert.Contains(t, film, `width: 640.00px`)
	assert.Contains(t, film, `left: 100.00px`) // (1280-640)/2 + posX(-220)
	assert.Contains(t, film, `rotate: 10.000deg`)
	assert.Contains(t, film, `opacity: 0.800`)
	assert.Contains(t, film, `filter: brightness(1.200) saturate(1.4)`)
	assert.Contains(t, film, `src="assets/2-cover.png#t=0,2.000"`)
	assert.Contains(t, film, `src="assets/3-bgm.mp3#t=0.000,5.000"`)
	assert.Contains(t, film, `kind="captions" src="subtitles/t1.vtt"`)
	require.Contains(t, res.Bundle.Subtitles, "subtitles/t1.vtt")
	assert.Contains(t, string(res.Bundle.Subtitles["subtitles/t1.vtt"]), "color: #ffffff")
	assert.Equal(t, []string{"assets/1-a.mp4", "assets/2-cover.png", "assets/3-bgm.mp3"}, res.Bundle.Media)
	assert.Empty(t, res.Warnings)

	// 字幕轨必须在最上层：第一个 section 是字幕
	firstSection := film[strings.Index(film, "<body>"):]
	assert.True(t, strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(firstSection, "<body>")), "<section>\n  <track"))

	// 回读：时间与媒体片段保持一致
	parsed, err := ParseOpenFilm(res.Bundle.FilmHTML)
	require.NoError(t, err)
	var allClips []OpenFilmClip
	for _, tr := range parsed.Doc.Tracks {
		allClips = append(allClips, tr.Clips...)
	}
	byID := map[string]*OpenFilmClip{}
	for i := range allClips {
		byID[allClips[i].ID] = &allClips[i]
	}
	require.NotNil(t, byID["c1"])
	assert.InDelta(t, 0, byID["c1"].At, 1e-9)
	assert.InDelta(t, 1, byID["c1"].In, 1e-9)
	assert.InDelta(t, 4, byID["c1"].Out, 1e-9)
	require.NotNil(t, byID["c2"])
	// 转场：c2 前移重叠量 min(0.4, 3*0.4, 2*0.4)=0.8→0.4
	assert.InDelta(t, 2.6, byID["c2"].At, 1e-9)
	require.NotNil(t, byID["c2"].Fades)
	assert.InDelta(t, 0.4, byID["c2"].Fades.In, 1e-9)
	require.NotNil(t, byID["c1"].Fades)
	assert.InDelta(t, 0.4, byID["c1"].Fades.Out, 1e-9)
	assert.InDelta(t, 0.5, *byID["bgm"].Volume, 1e-9)

	// 完整往返：导出 → 导入
	assets := map[string]AssetInfo{
		"assets/1-a.mp4":     {ID: "1", Duration: 10, Width: 1280, Height: 720},
		"assets/2-cover.png": {ID: "2", Width: 1920, Height: 1080},
		"assets/3-bgm.mp3":   {ID: "3", Duration: 10},
	}
	back, err := ImportOpenFilm(parsed.Doc, ImportOptions{
		ResolveAsset: func(src string) (AssetInfo, bool) { a, ok := assets[src]; return a, ok },
		ResolveCaption: func(src string) ([]byte, bool) {
			if data, ok := res.Bundle.Subtitles[src]; ok {
				return data, true
			}
			return nil, false
		},
	})
	require.NoError(t, err)
	require.NoError(t, back.Timeline.Validate())
	raw, err := json.Marshal(back.Timeline)
	require.NoError(t, err)
	var got ai.DSLTimeline
	require.NoError(t, json.Unmarshal(raw, &got))
	var clipEnds []float64
	var texts []string
	for _, tr := range got.Tracks {
		for _, c := range tr.Clips {
			clipEnds = append(clipEnds, c.End)
			if c.Text != "" {
				texts = append(texts, c.Text)
			}
		}
	}
	// c2 因转场前移 0.4s，结束时间随之提前；其余片段时间保持
	assert.ElementsMatch(t, []float64{3, 4.6, 5, 2, 3.5}, clipEnds)
	assert.ElementsMatch(t, []string{"Hello world", "Second"}, texts)
	assert.Equal(t, "640.00px", byID["c1"].Style["width"]) // 缩放换算为舞台盒子宽度
}

func TestExportOpenFilm_InvalidTimeline(t *testing.T) {
	_, err := ExportOpenFilm(&ai.DSLTimeline{FPS: 30, Duration: 1, Tracks: []ai.DSLTrack{
		{ID: "v1", Type: "video", Clips: []ai.DSLClip{{ID: "x", Start: 0, End: 1}}},
	}}, ExportOptions{AssetSrc: func(any) string { return "a" }})
	require.Error(t, err)
}

func TestExportOpenFilm_FastOnlyFeaturesWarn(t *testing.T) {
	tl := &ai.DSLTimeline{
		Version: "1.0", FPS: 30, Duration: 4, Canvas: ai.DSLCanvas{Width: 1280, Height: 720},
		Tracks: []ai.DSLTrack{
			{ID: "v1", Type: "video", Clips: []ai.DSLClip{
				{ID: "c1", AssetID: "1", Type: "video", Start: 0, End: 4,
					Params: map[string]any{"denoise": true, "interp": true, "pitch": false}},
			}},
			{ID: "t1", Type: "text", Clips: []ai.DSLClip{
				{ID: "cap1", Type: "text", Start: 0, End: 2, Text: "hi", Style: map[string]any{"animation": "typewriter"}},
			}},
		},
	}
	res, err := ExportOpenFilm(tl, ExportOptions{AssetSrc: func(any) string { return "assets/1-a.mp4" }})
	require.NoError(t, err)
	joined := strings.Join(res.Warnings, "\n")
	assert.Contains(t, joined, "audio denoise is a fast-mode")
	assert.Contains(t, joined, "frame interpolation (minterpolate) is a fast-mode")
	assert.Contains(t, joined, "pitch preservation toggle is a fast-mode")
	assert.Contains(t, joined, `animation "typewriter" is a fast-mode`)
}

// 回归：OpenFilm 严格校验 <track> 只收 kind/src/srclang/label，导出不得带 id 等额外属性。
func TestExportOpenFilm_TrackAttrsStrict(t *testing.T) {
	tl := &ai.DSLTimeline{
		Version: "1.0", FPS: 30, Duration: 2, Canvas: ai.DSLCanvas{Width: 640, Height: 360},
		Tracks: []ai.DSLTrack{
			{ID: "t1", Type: "text", Name: "字幕", Clips: []ai.DSLClip{
				{ID: "cap1", Type: "text", Start: 0, End: 2, Text: "hi"},
			}},
		},
	}
	res, err := ExportOpenFilm(tl, ExportOptions{AssetSrc: func(any) string { return "" }})
	require.NoError(t, err)
	htmlStr := string(res.Bundle.FilmHTML)
	assert.Contains(t, htmlStr, `<track kind="captions"`)
	assert.NotContains(t, htmlStr, `<track kind="captions" src="subtitles/t1.vtt" srclang="zh" label="字幕" id=`)
	for _, line := range strings.Split(htmlStr, "\n") {
		if strings.Contains(line, "<track ") {
			assert.NotContains(t, line, " id=")
		}
	}
}
