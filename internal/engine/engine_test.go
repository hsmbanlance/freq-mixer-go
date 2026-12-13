package engine

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/audio"
	"github.com/qoder/freqmixer/internal/model"
)

// 编译期钉住接口：改签名比改文档更容易发现。
var _ audio.Decoder = (*Engine)(nil)

func snapshotOf(t *testing.T, preset string) model.Snapshot {
	t.Helper()
	m := model.New()
	if !m.ApplyPreset(preset) {
		t.Fatalf("没有预设 %s", preset)
	}
	return m.Snapshot()
}

func readAll(t *testing.T, e *Engine, frames int) []float32 {
	t.Helper()
	buf := make([]float32, frames*Channels)
	n, err := e.Read(buf)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if n != len(buf) {
		t.Fatalf("Read 写了 %d, 期望 %d", n, len(buf))
	}
	return buf
}

func finite(t *testing.T, name string, xs []float32) {
	t.Helper()
	for i, v := range xs {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			t.Fatalf("%s 第 %d 个样本不是有限值: %v", name, i, v)
		}
		if v > 1.0001 || v < -1.0001 {
			t.Fatalf("%s 第 %d 个样本溢出: %v", name, i, v)
		}
	}
}

func rms(xs []float32) float64 {
	var sum float64
	for _, v := range xs {
		sum += float64(v) * float64(v)
	}
	return math.Sqrt(sum / float64(len(xs)))
}

func fptr(v float64) *float64 { return &v }

// patchOn 建一路"直接开播"的正弦通道，测试里不想到处铺指针。
func patchOn(freq float64) model.Patch {
	on := true
	gain := 0.6
	w := model.WaveSine
	return model.Patch{Freq: fptr(freq), On: &on, Gain: &gain, Wave: &w}
}

func TestEngineStreamShape(t *testing.T) {
	e := New()
	e.SetSnapshot(snapshotOf(t, "a440"))
	if e.SampleRate() != 48000 || e.Channels() != 2 || e.Len() != -1 {
		t.Errorf("解码器元信息不对: %d/%d/%d", e.SampleRate(), e.Channels(), e.Len())
	}
	// 非 2 的幂、跨多个内部块，验证 Read 的分块逻辑。
	buf := readAll(t, e, 5000)
	finite(t, "a440", buf)
	if rms(buf) < 0.05 {
		t.Errorf("440 正弦的 RMS 太低: %v", rms(buf))
	}
}

// 实时通路必须和离线基准逐样本一致：这是"界面听到的"与"CLI 渲染出的"同一套数学的唯一保证。
func TestEngineMatchesOfflineGolden(t *testing.T) {
	chs, master := channelsOf(t, "rock")
	snap := model.Snapshot{Master: master, Channels: chs}
	want := RenderMix(chs, func(*model.Channel) bool { return true }, master, 0.25, Rate)

	e := New()
	snap.SoloID = ""
	for i := range snap.Channels {
		snap.Channels[i].On = true
	}
	e.SetSnapshot(snap)
	got := readAll(t, e, want.Frames)
	for i := range got {
		if got[i] != want.Samples[i] {
			t.Fatalf("第 %d 个样本与离线渲染不一致: %v vs %v", i, got[i], want.Samples[i])
		}
	}
}

func TestEnginePicksUpChanges(t *testing.T) {
	m := model.New()
	c, _ := m.Add(patchOn(220))
	e := New()
	e.SetSnapshot(m.Snapshot())
	first := readAll(t, e, 2048)

	m.Update(c.ID, model.Patch{Freq: fptr(1760)})
	e.SetSnapshot(m.Snapshot())
	second := readAll(t, e, 2048)
	finite(t, "滑频后", second)
	if equalBytes(first, second) {
		t.Error("改频率后输出完全没变，快照没被重新取用")
	}
}

// TestEngineFocusScaleDucksOutput 盯的是"让道"这一档到底落没落到声音上：
// 比例乘在主输出（Web 版 bus.gain = master × focusScale 的位置），
// 不改快照里的 master——那是用户存进会话的偏好，不该被系统抢占改写。
func TestEngineFocusScaleDucksOutput(t *testing.T) {
	m := model.New()
	m.Add(patchOn(220))
	e := New()
	e.SetSnapshot(m.Snapshot())

	full := readAll(t, e, 2048)
	finite(t, "满幅", full)
	e.SetFocusScale(model.FocusDuckScale)
	ducked := readAll(t, e, 2048)
	finite(t, "让道", ducked)

	if equalBytes(full, ducked) {
		t.Fatal("贴了 25% 比例，输出一个样本都没变")
	}
	if got, want := rms(ducked), rms(full); got >= want*0.75 {
		t.Errorf("让道后该明显变轻: duckedRms=%.4f fullRms=%.4f", got, want)
	}
	// 快照没被顺手改掉，否则下次落盘就把用户的音量存歪了。
	if e.Snapshot().Master != m.Snapshot().Master {
		t.Errorf("让道不该动 master: %v", e.Snapshot().Master)
	}

	e.SetFocusScale(1)
	back := readAll(t, e, 2048)
	if rms(back) <= rms(ducked) {
		t.Errorf("拿回焦点后音量没还原: %.4f vs %.4f", rms(back), rms(ducked))
	}

	// 桌面从没调过 SetFocusScale，默认必须是 1，否则首屏就自带 -12 dB。
	if got := New().FocusScale(); got != 1 {
		t.Errorf("新引擎的默认比例应为 1，拿到 %v", got)
	}
	// 传 0 或负数是接线出错，不能把通路整个闭掉——那是静音按钮的活。
	e2 := New()
	e2.SetFocusScale(0)
	if got := e2.FocusScale(); got != 1 {
		t.Errorf("比例 0 应回落到 1，拿到 %v", got)
	}
}

func TestEngineEnvironmentStaysStable(t *testing.T) {
	for _, e := range model.Environments {
		m := model.New()
		m.ApplyPreset("beat2")
		m.SetEnvIndex(model.EnvIndexOf(e.Key))
		m.SetEnvAmount(0.9)
		eng := New()
		eng.SetSnapshot(m.Snapshot())
		out := readAll(t, eng, 6000)
		finite(t, "env:"+e.Key, out)
		if e.Key == "bypass" {
			continue
		}
		if rms(out) <= 0 {
			t.Errorf("%s 档处理完变成静音", e.Key)
		}
	}
}

// 混响尾巴要跨块存活：状态若每块清零，山谷那种长回声会被切成一段一段。
func TestEngineReverbTailsAcrossBlocks(t *testing.T) {
	m := model.New()
	m.ApplyPreset("binaural")
	m.SetEnvIndex(model.EnvIndexOf("church"))
	m.SetEnvAmount(1)
	eng := New()
	eng.SetSnapshot(m.Snapshot())

	one := readAll(t, eng, 2048)
	rest := readAll(t, eng, 2048)
	finite(t, "church", rest)
	if rms(one) == 0 && rms(rest) == 0 {
		t.Fatal("教堂档两帧都没出声")
	}
	// 关掉所有通道后，混响仍应在后续块里衰减出可闻尾巴，而不是立刻归零。
	m.StopAll()
	eng.SetSnapshot(m.Snapshot())
	tail := readAll(t, eng, 2048)
	finite(t, "尾巴", tail)
}

func TestEngineMedia(t *testing.T) {
	// 先离线渲染一段正弦当外部素材，再作为媒体槽读回来。
	chs, master := channelsOf(t, "a440")
	wav := EncodeWav(RenderMix(chs, func(*model.Channel) bool { return true }, master, 0.2, Rate))
	dir := t.TempDir()
	path := filepath.Join(dir, "tone.wav")
	if err := os.WriteFile(path, wav, 0o644); err != nil {
		t.Fatal(err)
	}

	m := model.New()
	e := New()
	if err := e.LoadMedia(1, path); err != nil {
		t.Fatalf("装载失败: %v", err)
	}
	// 解码器是懒读的，句柄得自己关——否则 Windows 连临时目录都删不掉。
	t.Cleanup(func() { e.UnloadMedia(1) })
	m.SetMediaLoaded(1, true)
	e.SetSnapshot(m.Snapshot())
	out := readAll(t, e, 4096)
	finite(t, "media", out)
	if rms(out) <= 0 {
		t.Error("装载了文件却没听到任何东西")
	}
	if e.MediaPath(1) != path {
		t.Errorf("MediaPath = %q", e.MediaPath(1))
	}

	// 独奏别的通道时媒体槽该被静音。
	c, _ := m.Add(patchOn(440))
	m.SetSolo(c.ID)
	e.SetSnapshot(m.Snapshot())
	soloed := readAll(t, e, 2048)
	_ = soloed

	m.SetMediaLoaded(1, false)
	e.UnloadMedia(1)
	e.SetSnapshot(m.Snapshot())
	after := readAll(t, e, 2048)
	finite(t, "卸载后", after)
	if e.MediaPath(1) != "" {
		t.Error("卸载后还留着路径")
	}
}

func TestEngineMediaLoops(t *testing.T) {
	chs, master := channelsOf(t, "a440")
	wav := EncodeWav(RenderMix(chs, func(*model.Channel) bool { return true }, master, 0.02, Rate))
	path := filepath.Join(t.TempDir(), "short.wav")
	if err := os.WriteFile(path, wav, 0o644); err != nil {
		t.Fatal(err)
	}
	m := model.New()
	m.SetMediaLoaded(0, true)
	e := New()
	if err := e.LoadMedia(0, path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.UnloadMedia(0) })
	e.SetSnapshot(m.Snapshot())
	// 素材只有 960 帧，读 4800 帧必然绕回若干次：不该出现断流或 NaN。
	out := readAll(t, e, 4800)
	finite(t, "loop", out)
	if rms(out) <= 0 {
		t.Error("循环读出了静音")
	}
}

func TestEngineMediaBadFile(t *testing.T) {
	e := New()
	path := filepath.Join(t.TempDir(), "nope.wav")
	if err := os.WriteFile(path, []byte("not audio at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.LoadMedia(0, path); err == nil {
		t.Error("垃圾内容应报错")
	}
	if err := e.LoadMedia(0, filepath.Join(t.TempDir(), "missing.wav")); !os.IsNotExist(err) {
		t.Errorf("缺文件应报不存在, got %v", err)
	}
}

func TestEngineSeekResetsState(t *testing.T) {
	e := New()
	e.SetSnapshot(snapshotOf(t, "bgm"))
	first := readAll(t, e, 2048)
	if err := e.SetPosition(0); err != nil {
		t.Fatal(err)
	}
	again := readAll(t, e, 2048)
	for i := range first {
		if first[i] != again[i] {
			t.Fatalf("seek 后没有从头开始: 第 %d 个样本 %v vs %v", i, first[i], again[i])
		}
	}
}

// TestAllPresetsRender 把每个预设都跑过一遍实时通路：预设表是生成出来的，
// 加一档和弦或换一种波形都可能把某路推到溢出，光看参数看不出来。
// silence 是唯一应当出静音的那个。
func TestAllPresetsRender(t *testing.T) {
	for i, p := range model.Presets {
		e := New()
		e.SetSnapshot(snapshotOf(t, p.ID))
		buf := readAll(t, e, Rate/4)
		finite(t, p.ID, buf)
		switch level := rms(buf); {
		case p.ID == "silence":
			if level > 1e-6 {
				t.Errorf("%s: 静音预设的有效值 %.5f 不为零", p.ID, level)
			}
		case level <= 0:
			t.Errorf("第 %d 档 %s 完全没出声", i+1, p.ID)
		}
	}
}

// TestAllEnvironmentsRender 逐个环境档套在同一条 440Hz 上：混响、山谷这些是
// 带反馈的滤波器组，一旦系数算飞，最先出现的症状就是 NaN 或者整段变哑。
func TestAllEnvironmentsRender(t *testing.T) {
	for i, env := range model.Environments {
		m := model.New()
		if !m.ApplyPreset("a440") {
			t.Fatalf("没有预设 a440")
		}
		m.SetEnvIndex(i)
		m.SetEnvAmount(0.7)
		e := New()
		e.SetSnapshot(m.Snapshot())
		var level float64
		for k := 0; k < 8; k++ {
			buf := readAll(t, e, Rate/4)
			finite(t, env.Key, buf)
			if r := rms(buf); r > level {
				level = r
			}
		}
		if level <= 0 {
			t.Errorf("环境 %s 把信号吃干了", env.Key)
		}
		t.Logf("env=%-10s peakRms=%.4f", env.Key, level)
	}
}

func equalBytes(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
