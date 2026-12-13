package model

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func f64(v float64) *float64 { return &v }
func bp(v bool) *bool        { return &v }
func sp(v string) *string    { return &v }
func wp(v Wave) *Wave        { return &v }
func tp(v Target) *Target    { return &v }

func TestAddClampsAndDefaults(t *testing.T) {
	m := New()
	c, err := m.Add(Patch{Freq: f64(99999), Gain: f64(3), Pan: f64(-9), Wave: wp(Wave("hush"))})
	if err != nil {
		t.Fatal(err)
	}
	if c.Freq != FreqMax || c.Gain != 1 || c.Pan != -1 {
		t.Errorf("越界值没夹住: %+v", c)
	}
	if c.Wave != WaveSine || c.Target != TargetAmp {
		t.Errorf("未知波型/目标没退回默认: %s %s", c.Wave, c.Target)
	}
	if c.On || c.Mute || c.Glide {
		t.Error("新建通道默认应静默")
	}
	if c.Name != "Sine 1" {
		t.Errorf("默认名 = %q", c.Name)
	}
	if c.Sustain != 1 {
		t.Errorf("sustain 默认 = %v", c.Sustain)
	}
}

func TestChannelLimit(t *testing.T) {
	m := New()
	for i := 0; i < MaxChannels; i++ {
		if _, err := m.Add(Patch{}); err != nil {
			t.Fatalf("第 %d 路不该失败: %v", i+1, err)
		}
	}
	if _, err := m.Add(Patch{}); err != errChannelLimit {
		t.Errorf("超上限应报通道数已满, got %v", err)
	}
	if m.Size() != MaxChannels {
		t.Errorf("Size = %d", m.Size())
	}
}

func TestPhaseNormalises(t *testing.T) {
	m := New()
	c, _ := m.Add(Patch{Phase: f64(450)})
	if c.Phase != 90 {
		t.Errorf("Phase 450 → %v, 期望绕回 90", c.Phase)
	}
	c, _ = m.Add(Patch{Phase: f64(-90)})
	if c.Phase != 270 {
		t.Errorf("Phase -90 → %v, 期望 270", c.Phase)
	}
}

func TestUpdateOnlyTouchesModule(t *testing.T) {
	m := New()
	c, _ := m.Add(Patch{Name: sp("Kick"), Freq: f64(60), Gain: f64(0.9)})
	before := c.Clone()
	m.Update(c.ID, Patch{Pan: f64(0.4)})
	if c.Name != before.Name || c.Freq != before.Freq || c.Gain != before.Gain || c.Wave != before.Wave {
		t.Errorf("只给 pan 却动了别的字段: %+v vs %+v", c, before)
	}
	if c.Pan != 0.4 {
		t.Errorf("Pan = %v", c.Pan)
	}
	m.Update("nope", Patch{Gain: f64(1)}) // 未知 id 静默返回
	m.Update(c.ID, Patch{Freq: f64(1)})
	if c.Freq != FreqMin {
		t.Errorf("Freq 下限夹取失败: %v", c.Freq)
	}
}

func TestAudibleAndSolo(t *testing.T) {
	m := New()
	a, _ := m.Add(Patch{On: bp(true)})
	b, _ := m.Add(Patch{On: bp(true)})
	c, _ := m.Add(Patch{On: bp(true), Mute: bp(true)})
	if m.ActiveCount() != 2 {
		t.Errorf("静音那路不该算活跃: %d", m.ActiveCount())
	}
	m.SetSolo(b.ID)
	if m.ActiveCount() != 1 || !m.IsAudible(b) || m.IsAudible(a) {
		t.Error("独奏没有只留下一路")
	}
	m.SetSolo(b.ID)
	if m.SoloID != "" {
		t.Error("再点一次应取消独奏")
	}
	m.Remove(b.ID)
	if m.SoloID != "" {
		t.Error("删掉独奏通道要一并清 SoloID")
	}
	_ = c
}

func TestMediaSlots(t *testing.T) {
	m := New()
	for i := 0; i < MediaSlotCount; i++ {
		if m.HasMedia(i) || m.MediaAudible(i) {
			t.Errorf("槽 %d 空着却算可听", i)
		}
	}
	m.SetMediaLoaded(1, true)
	m.SetSolo(MediaID(1))
	if !m.MediaAudible(1) {
		t.Error("独奏已装载的媒体槽应可听")
	}
	if m.MediaAudible(0) {
		t.Error("未装载的槽永远不可听")
	}
	m.UpdateMedia(1, f64(5), f64(-3), bp(true))
	md := m.MediaAt(1)
	if md.Gain != 1 || md.Pan != -1 || !md.Mute || m.MediaAudible(1) {
		t.Errorf("媒体参数没夹/静音判定不对: %+v", md)
	}
	m.SetMediaLoaded(1, false)
	if m.SoloID != "" {
		t.Error("卸下正在独奏的媒体要清独奏")
	}
	if m.LoadedMediaCount() != 0 {
		t.Errorf("LoadedMediaCount = %d", m.LoadedMediaCount())
	}
}

func TestEnvironmentSelection(t *testing.T) {
	m := New()
	if m.EnvSpec().Key != "bypass" {
		t.Errorf("默认应直出, got %s", m.EnvSpec().Key)
	}
	m.SetEnvIndex(len(Environments) + 5)
	if m.EnvIndex != 0 {
		t.Errorf("越界档位应回直出: %d", m.EnvIndex)
	}
	m.SetEnvIndex(2)
	m.SetEnvAmount(3)
	if m.EnvAmount != 1 {
		t.Errorf("EnvAmount 上限夹取失败: %v", m.EnvAmount)
	}
	if m.EnvSpec().Key != Environments[2].Key {
		t.Errorf("EnvSpec = %s", m.EnvSpec().Key)
	}
}

func TestPresetApplyAndClear(t *testing.T) {
	m := New()
	if m.ApplyPreset("does-not-exist") {
		t.Error("未知预设应返回 false 且不动状态")
	}
	if m.Size() != 0 {
		t.Error("未知预设不该改通道")
	}
	for _, id := range []string{"rock", "guoyue", "voice", "bgm"} {
		if !m.ApplyPreset(id) {
			t.Fatalf("预设 %s 没找到", id)
		}
		if m.Size() == 0 {
			t.Errorf("预设 %s 没有通道", id)
		}
		for _, c := range m.Channels() {
			if !c.On {
				t.Errorf("预设 %s 的 %s 应默认开播", id, c.Name)
			}
			if c.Freq < FreqMin || c.Freq > FreqMax {
				t.Errorf("预设 %s 的 %s 频率越界: %v", id, c.Name, c.Freq)
			}
		}
	}
	m.StopAll()
	if m.ActiveCount() != 0 {
		t.Error("StopAll 后不该有可听通道")
	}
	m.StartAll()
	if m.ActiveCount() != m.Size() {
		t.Error("StartAll 后应全部可听")
	}
	m.Clear()
	if m.Size() != 0 || m.SoloID != "" {
		t.Error("Clear 没清空")
	}
}

func TestSubscribeOnceUnsubscribe(t *testing.T) {
	m := New()
	n := 0
	off := m.Subscribe(func() { n++ })
	m.SetMaster(0.5)
	off()
	off()
	m.SetMaster(0.6)
	if n != 1 {
		t.Errorf("退订后仍在广播: n=%d", n)
	}
}

func TestSnapshotIsDetached(t *testing.T) {
	m := New()
	c, _ := m.Add(Patch{Freq: f64(440), On: bp(true)})
	s := m.Snapshot()
	m.Update(c.ID, Patch{Freq: f64(880)})
	if s.Channels[0].Freq != 440 {
		t.Error("快照被后续修改污染了")
	}
	if s.Master != m.Master || s.Env.Key != m.EnvSpec().Key {
		t.Error("快照没带上全局状态")
	}
}

func TestSessionRoundTrip(t *testing.T) {
	m := New()
	m.ApplyPreset("phase")
	m.SetMaster(0.3)
	m.SetEnvIndex(4)
	m.SetEnvAmount(0.55)
	solo := m.Channels()[1]
	m.SetSolo(solo.ID)

	dir := t.TempDir()
	if err := SaveSessionJSON(dir, m); err != nil {
		t.Fatal(err)
	}
	back := New()
	ok, err := LoadSessionJSON(dir, back)
	if err != nil || !ok {
		t.Fatalf("读回失败 ok=%v err=%v", ok, err)
	}
	if back.Master != 0.3 || back.EnvIndex != 4 || back.EnvAmount != 0.55 {
		t.Errorf("全局状态没还原: %+v", back)
	}
	if back.Size() != m.Size() {
		t.Fatalf("通道数 %d vs %d", back.Size(), m.Size())
	}
	if back.SoloID != "" {
		t.Error("会话不该带独奏")
	}
	for i, c := range back.Channels() {
		want := m.Channels()[i]
		if c.Name != want.Name || c.Freq != want.Freq || c.Gain != want.Gain || c.Pan != want.Pan ||
			c.Phase != want.Phase || c.Wave != want.Wave || c.Target != want.Target ||
			c.LFO != want.LFO || c.Depth != want.Depth || c.Attack != want.Attack ||
			c.Decay != want.Decay || c.Sustain != want.Sustain || c.Release != want.Release ||
			c.Mute != want.Mute || c.Glide != want.Glide {
			t.Errorf("通道 %d 还原不一致:\n got %+v\nwant %+v", i, c, want)
		}
		if c.On {
			t.Errorf("通道 %d 恢复后不该自动发声", i)
		}
		if c.ID == want.ID {
			t.Errorf("通道 %d 的 id 撞了，会话里的 id 不该被复用", i)
		}
	}
}

// 磁盘格式必须与另两版互通：这里钉住键名与蛇形拼写。
func TestSessionWireFormat(t *testing.T) {
	m := New()
	m.Add(Patch{Name: sp("Sub"), Freq: f64(50), Depth: f64(0.4), Target: tp(TargetPhase), Phase: f64(120)})
	raw, err := json.Marshal(m.ToState())
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got["v"].(float64) != 3 {
		t.Errorf("v = %v", got["v"])
	}
	if _, ok := got["env"].(map[string]any)["key"]; !ok {
		t.Error("env 要按 key 存，不能存下标")
	}
	ch := got["channels"].([]any)[0].(map[string]any)
	for _, k := range []string{"lfo_depth", "lfo_target", "phase", "glide", "mute", "wave", "name"} {
		if _, ok := ch[k]; !ok {
			t.Errorf("会话缺键 %q: %s", k, raw)
		}
	}
	if _, ok := ch["on"]; ok {
		t.Error("会话不该写 on")
	}
	if _, ok := ch["id"]; ok {
		t.Error("会话不该写 id")
	}
	if ch["lfo_target"] != "phase" {
		t.Errorf("lfo_target = %v", ch["lfo_target"])
	}
}

// 驼峰拼写的旧 Web 会话也要读得回来。
func TestSessionAcceptsCamelCase(t *testing.T) {
	raw := `{"v":3,"master":0.4,"channels":[{"name":"Old","freq":220,"lfoDepth":0.6,"lfoTarget":"phase"}]}`
	var s SavedState
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	m := New()
	if n := m.LoadState(s); n != 1 {
		t.Fatalf("LoadState = %d", n)
	}
	c := m.Channels()[0]
	if c.Depth != 0.6 || c.Target != TargetPhase {
		t.Errorf("驼峰键没被认: depth=%v target=%s", c.Depth, c.Target)
	}
	if m.Master != 0.4 {
		t.Errorf("Master = %v", m.Master)
	}
}

func TestLoadTruncatesToLimit(t *testing.T) {
	m := New()
	s := SavedState{}
	for i := 0; i < MaxChannels+5; i++ {
		s.Channels = append(s.Channels, SessionChannel{Name: sp("x")})
	}
	if got := m.LoadState(s); got != MaxChannels {
		t.Errorf("LoadState = %d, 上限 %d", got, MaxChannels)
	}
}

func TestPosFreqRoundTrip(t *testing.T) {
	for _, pos := range []float64{0, 137, 500, 1000} {
		if got := FreqToPos(PosToFreq(pos)); math.Abs(got-pos) > 1e-9 {
			t.Errorf("pos %v → %v, 折回 %v", pos, PosToFreq(pos), got)
		}
	}
	if PosToFreq(-5) != FreqMin || PosToFreq(1200) != FreqMax {
		t.Error("pos→freq 没夹端点")
	}
}

func TestNoiseCursorSpacing(t *testing.T) {
	seen := map[int]bool{}
	for i := 0; i < MaxChannels; i++ {
		s := NoiseStartAt(i)
		if seen[s] {
			t.Errorf("第 %d 路的游标起点 %d 与前面的重叠", i, s)
		}
		seen[s] = true
	}
	for _, w := range []Wave{WaveWhite, WavePink, WaveBrown} {
		tab := NoiseTable(w)
		if len(tab) != NoiseTableSize {
			t.Fatalf("%s 表长 %d", w, len(tab))
		}
		peak := 0.0
		for _, v := range tab {
			if math.IsNaN(float64(v)) || math.Abs(float64(v)) > 1.0001 {
				t.Fatalf("%s 表里有异常值 %v", w, v)
			}
			peak = math.Max(peak, math.Abs(float64(v)))
		}
		if peak != 1 {
			t.Errorf("%s 峰值归一后 = %v, 期望 1", w, peak)
		}
	}
	if NoiseTable(WaveSine) != nil {
		t.Error("正弦不该有色噪声表")
	}
}

func TestSessionPathEmptyDirIsNoop(t *testing.T) {
	m := New()
	if err := SaveSessionJSON("", m); err != nil {
		t.Errorf("空目录不该报错: %v", err)
	}
	ok, err := LoadSessionJSON("", m)
	if ok || err != nil {
		t.Errorf("空目录读回应是 false/nil, got %v/%v", ok, err)
	}
	if ok, err := LoadSessionJSON(filepath.Join(t.TempDir(), "nope"), m); ok || err != nil {
		t.Errorf("会话还没存过时应是 false/nil, got %v/%v", ok, err)
	}
	bad := t.TempDir()
	if err := os.WriteFile(filepath.Join(bad, SessionFile), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSessionJSON(bad, m); err == nil {
		t.Error("坏文件应报错而不是静默返回")
	}
}
