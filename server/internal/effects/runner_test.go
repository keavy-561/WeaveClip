package effects

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func nodeOrSkip(t *testing.T) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available")
	}
	return node
}

func writeScript(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "fake.mjs")
	require.NoError(t, os.WriteFile(p, []byte(body), 0o644))
	return p
}

func TestRunner_RenderParsesProgressAndResult(t *testing.T) {
	node := nodeOrSkip(t)
	script := writeScript(t, `
console.log(JSON.stringify({type:"progress",progress:0.25}));
console.log(JSON.stringify({type:"note",text:"openfilm: retrying"}));
console.log(JSON.stringify({type:"progress",progress:1}));
console.log(JSON.stringify({type:"result",ok:true,out:"/tmp/o.mp4",seconds:3.5,notes:["openfilm: retrying"]}));
`)
	r := NewRunner(node, script, "")
	var progress []float64
	res, err := r.Render(context.Background(), t.TempDir(), "/tmp/o.mp4", Options{FPS: 30}, func(p float64) { progress = append(progress, p) })
	require.NoError(t, err)
	assert.Equal(t, []float64{0.25, 1}, progress)
	assert.InDelta(t, 3.5, res.Seconds, 1e-9)
	assert.Equal(t, []string{"openfilm: retrying"}, res.Notes)
}

func TestRunner_RenderErrorEvent(t *testing.T) {
	node := nodeOrSkip(t)
	script := writeScript(t, `
console.log(JSON.stringify({type:"error",ok:false,message:"openfilm render exited 1:\nboom"}));
process.exit(1);
`)
	r := NewRunner(node, script, "")
	_, err := r.Render(context.Background(), t.TempDir(), "/tmp/o.mp4", Options{}, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "boom")
}

func TestRunner_RenderNoResult(t *testing.T) {
	node := nodeOrSkip(t)
	script := writeScript(t, `console.log("not json");`)
	r := NewRunner(node, script, "")
	_, err := r.Render(context.Background(), t.TempDir(), "/tmp/o.mp4", Options{}, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no result")
}

func TestRunner_Available(t *testing.T) {
	node := nodeOrSkip(t)
	okScript := writeScript(t, `console.log(JSON.stringify({ok:true,details:{node:"v22"}}));`)
	r := NewRunner(node, okScript, "")
	ok, reason := r.Available(context.Background())
	assert.True(t, ok)
	assert.Empty(t, reason)

	badScript := writeScript(t, `console.log(JSON.stringify({ok:false,reason:"chromium-headless-shell not installed"}));`)
	r = NewRunner(node, badScript, "")
	ok, reason = r.Available(context.Background())
	assert.False(t, ok)
	assert.Contains(t, reason, "chromium-headless-shell")

	r = NewRunner(node, filepath.Join(t.TempDir(), "missing.mjs"), "")
	ok, reason = r.Available(context.Background())
	assert.False(t, ok)
	assert.Contains(t, reason, "missing")

	var nilRunner *Runner
	ok, _ = nilRunner.Available(context.Background())
	assert.False(t, ok)
}

func TestRunner_RenderTimeout(t *testing.T) {
	node := nodeOrSkip(t)
	script := writeScript(t, `setTimeout(()=>{}, 60000);`)
	r := NewRunner(node, script, "")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_, err := r.Render(ctx, t.TempDir(), "/tmp/o.mp4", Options{Timeout: time.Hour}, nil)
	require.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "signal") || strings.Contains(err.Error(), "killed") || strings.Contains(err.Error(), "no result"), err.Error())
}

func TestFromConfig(t *testing.T) {
	r := FromConfig("effects-renderer", "", "")
	assert.True(t, filepath.IsAbs(r.Script))
	assert.True(t, strings.HasSuffix(r.Script, filepath.Join("effects-renderer", "render.mjs")))
	assert.Equal(t, "node", r.Node)
	assert.NotEmpty(t, r.BrowsersPath)
}
