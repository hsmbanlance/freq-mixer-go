package model

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

// web-constants.json 是 tools/gen.mjs 从 Web 版（规范口径）现场算出来的快照。
// 手写的那几张表（环境、波型常量、数字分隔符）没有生成器兜底，就靠这个文件卡住：
// 漂一个数字，三版对拍的基线就静默错位。

type fixture struct {
	Presets []struct {
		ID       string  `json:"id"`
		Label    string  `json:"label"`
		Hint     string  `json:"hint"`
		Channels []slice `json:"channels"`
	} `json:"presets"`
	Environments []struct {
		Key        string  `json:"key"`
		Label      string  `json:"label"`
		Rt60       float64 `json:"rt60"`
		PreDelayMs float64 `json:"preDelayMs"`
		HpHz       float64 `json:"hpHz"`
		LpHz       float64 `json:"lpHz"`
		Wet        float64 `json:"wet"`
		Taps       []struct {
			Ms  float64 `json:"ms"`
			DB  float64 `json:"db"`
			Pan float64 `json:"pan"`
		} `json:"taps"`
	} `json:"environments"`
	Waves          []string  `json:"waves"`
	FreqMin        float64   `json:"freqMin"`
	FreqMax        float64   `json:"freqMax"`
	MaxChannels    int       `json:"maxChannels"`
	PhaseMax       float64   `json:"phaseMax"`
	LFORateMax     float64   `json:"lfoRateMax"`
	LFOPhaseDeg    float64   `json:"lfoPhaseDeg"`
	EnvStageMax    float64   `json:"envStageMax"`
	MediaSlotCount int       `json:"mediaSlotCount"`
	NoiseTableSize int       `json:"noiseTableSize"`
	NoiseStart     []int     `json:"noiseStart"`
	NoisePinkHead  []float64 `json:"noisePinkHead"`
	NoiseBrownTail []float64 `json:"noiseBrownTail"`
	NoiseWhiteHead []float64 `json:"noiseWhiteHead"`
	LFOTableSize   int       `json:"lfoTableSize"`
	LFOSample      []float64 `json:"lfoSample"`
	StageK         []float64 `json:"stageK"`
	DecimalComma   []string  `json:"decimalComma"`
	GroupSpace     []string  `json:"groupSpace"`
	LocaleCount    int       `json:"localeCount"`
	EnvFreqMax     float64   `json:"envFreqMax"`
	IrSeconds      []float64 `json:"irSeconds"`
	WetLevel       []float64 `json:"wetLevel"`
}

// slice 只为让 channels 的存在性检查简单一点：内容在 preset 断言里逐条查。
type slice map[string]any

func loadFixture(t *testing.T) fixture {
	t.Helper()
	raw, err := os.ReadFile("testdata/web-constants.json")
	if err != nil {
		t.Fatalf("读不到对拍基线（先跑 node tools/gen.mjs）: %v", err)
	}
	var f fixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("基线解析失败: %v", err)
	}
	return f
}

func stringsJoin(xs []string) string {
	out := ""
	for i, x := range xs {
		if i > 0 {
			out += ","
		}
		out += x
	}
	return out
}

func near(a, b float64) bool { return math.Float64bits(a) == math.Float64bits(b) }

func TestConstantsMatchWeb(t *testing.T) {
	f := loadFixture(t)
	floating := []struct {
		name string
		got  float64
		want float64
	}{
		{"FreqMin", FreqMin, f.FreqMin},
		{"FreqMax", FreqMax, f.FreqMax},
		{"PhaseMax", PhaseMax, f.PhaseMax},
		{"LFORateMax", LFORateMax, f.LFORateMax},
		{"LFOPhaseDeg", LFOPhaseDeg, f.LFOPhaseDeg},
		{"EnvStageMax", EnvStageMax, f.EnvStageMax},
		{"EnvFreqMax", EnvFreqMax, f.EnvFreqMax},
		{"LocaleCount", float64(len(LocaleKeys)), float64(f.LocaleCount)},
	}
	counting := []struct {
		name string
		got  int
		want int
	}{
		{"MaxChannels", MaxChannels, f.MaxChannels},
		{"MediaSlotCount", MediaSlotCount, f.MediaSlotCount},
		{"NoiseTableSize", NoiseTableSize, f.NoiseTableSize},
		{"LFOTableSize", LFOTableSize, f.LFOTableSize},
	}
	for _, c := range floating {
		if c.got != c.want {
			t.Errorf("%s = %v, Web 版 %v", c.name, c.got, c.want)
		}
	}
	for _, c := range counting {
		if c.got != c.want {
			t.Errorf("%s = %d, Web 版 %d", c.name, c.got, c.want)
		}
	}
	if len(Waves) != len(f.Waves) {
		t.Fatalf("波型数量 %d, Web 版 %d", len(Waves), len(f.Waves))
	}
	for i, w := range f.Waves {
		if string(Waves[i]) != w {
			t.Errorf("Waves[%d] = %q, Web 版 %q", i, Waves[i], w)
		}
	}
	if stringsJoin(DecimalCommaCodes) != stringsJoin(f.DecimalComma) {
		t.Errorf("DecimalCommaCodes = %v, Web 版 %v", DecimalCommaCodes, f.DecimalComma)
	}
	if stringsJoin(GroupSpaceCodes) != stringsJoin(f.GroupSpace) {
		t.Errorf("GroupSpaceCodes = %v, Web 版 %v", GroupSpaceCodes, f.GroupSpace)
	}
}

func TestEnvironmentsMatchWeb(t *testing.T) {
	f := loadFixture(t)
	if len(Environments) != len(f.Environments) {
		t.Fatalf("环境档数 %d, Web 版 %d", len(Environments), len(f.Environments))
	}
	for i, want := range f.Environments {
		got := Environments[i]
		if got.Key != want.Key || got.Label != want.Label {
			t.Errorf("Environments[%d] = %s/%s, Web 版 %s/%s", i, got.Key, got.Label, want.Key, want.Label)
		}
		if got.Rt60 != want.Rt60 || got.PreDelayMs != want.PreDelayMs ||
			got.HpHz != want.HpHz || got.LpHz != want.LpHz || got.Wet != want.Wet {
			t.Errorf("Environments[%s] 数值漂移: %+v vs %+v", got.Key, got, want)
		}
		if len(got.Taps) != len(want.Taps) {
			t.Errorf("Environments[%s] 回声数 %d, Web 版 %d", got.Key, len(got.Taps), len(want.Taps))
			continue
		}
		for j, tp := range want.Taps {
			if got.Taps[j] != (Tap{Ms: tp.Ms, DB: tp.DB, Pan: tp.Pan}) {
				t.Errorf("Environments[%s].taps[%d] = %+v, Web 版 %+v", got.Key, j, got.Taps[j], tp)
			}
		}
		if !near(IrSeconds(got), f.IrSeconds[i]) {
			t.Errorf("irSeconds(%s) = %v, Web 版 %v", got.Key, IrSeconds(got), f.IrSeconds[i])
		}
		if !near(WetLevel(got, 0.7), f.WetLevel[i]) {
			t.Errorf("wetLevel(%s, .7) = %v, Web 版 %v", got.Key, WetLevel(got, 0.7), f.WetLevel[i])
		}
	}
}

func TestNoiseTableMatchesWeb(t *testing.T) {
	f := loadFixture(t)
	// 基线是按 [0,1,5,11,-3] 这几个下标算的，含一个负数：越界与绕回都要覆盖。
	for k, idx := range []int{0, 1, 5, 11, -3} {
		if got := NoiseStartAt(idx); got != f.NoiseStart[k] {
			t.Errorf("noiseStartAt(%d) = %d, Web 版 %d", idx, got, f.NoiseStart[k])
		}
	}
	heads := []struct {
		name string
		got  []float32
		want []float64
	}{
		{"pink head", NoiseTable(WavePink), f.NoisePinkHead},
		{"brown tail", NoiseTable(WaveBrown)[NoiseTableSize-8:], f.NoiseBrownTail},
		{"white head", NoiseTable(WaveWhite), f.NoiseWhiteHead},
	}
	for _, h := range heads {
		for i, want := range h.want {
			if float64(h.got[i]) != want {
				t.Errorf("noise %s[%d] = %v, Web 版 %v", h.name, i, h.got[i], want)
			}
		}
	}
}

func TestModulationMatchesWeb(t *testing.T) {
	f := loadFixture(t)
	phases := []float64{0, 0.125, 0.25, 0.5, 0.999}
	for i, p := range phases {
		if got := LFOSample(LFOCurve(), p); !near(got, f.LFOSample[i]) {
			t.Errorf("lfoSample(%v) = %v, Web 版 %v", p, got, f.LFOSample[i])
		}
	}
	durations := []float64{0, 0.01, 0.5, 8}
	for i, d := range durations {
		if got := StageK(d, 48000); !near(got, f.StageK[i]) {
			t.Errorf("stageK(%v) = %v, Web 版 %v", d, got, f.StageK[i])
		}
	}
}

func TestPresetsMatchWeb(t *testing.T) {
	f := loadFixture(t)
	if len(Presets) != len(f.Presets) {
		t.Fatalf("预设数 %d, Web 版 %d", len(Presets), len(f.Presets))
	}
	for i, want := range f.Presets {
		got := Presets[i]
		if got.ID != want.ID || got.Label != want.Label || got.Hint != want.Hint {
			t.Errorf("Presets[%d] = %s/%s, Web 版 %s/%s", i, got.ID, got.Label, want.ID, want.Label)
		}
		if len(got.Channels) != len(want.Channels) {
			t.Errorf("preset %s 通道数 %d, Web 版 %d", got.ID, len(got.Channels), len(want.Channels))
			continue
		}
		// 逐字段比对：生成器没跑、或跑了又手改了某一行，都会在这里露出来。
		for j, w := range want.Channels {
			g := got.Channels[j]
			if g.Name != w.str("name") || g.Freq != w.num("freq") || g.Gain != w.num("gain") ||
				g.Pan != w.num("pan") || g.Phase != w.numOr("phase", 0) || string(g.Wave) != w.str("wave") ||
				g.On != w.bool("on") || g.LFO != w.numOr("lfo", 0) || g.Depth != w.numOr("lfoDepth", 0) ||
				string(g.Target) != w.strOr("lfoTarget", "amp") || g.Attack != w.numOr("attack", 0) ||
				g.Decay != w.numOr("decay", 0) || g.Sustain != w.numOr("sustain", 1) ||
				g.Release != w.numOr("release", 0) {
				t.Errorf("preset %s 通道 %d 漂移:\n got %+v\nwant %+v", got.ID, j, g, w)
			}
		}
	}
}

func (s slice) str(k string) string {
	v, _ := s[k].(string)
	return v
}

// num 用于必填字段：缺了返回 NaN，比对必然失败，等于把"基线少写了这一项"也当成漂移。
func (s slice) num(k string) float64 {
	v, ok := s[k].(float64)
	if !ok {
		return math.NaN()
	}
	return v
}

// numOr / strOr 复刻生成期的默认值：Web 版预设对象省略的字段，生成器已经填成默认写进 Go 表。
func (s slice) numOr(k string, def float64) float64 {
	if v, ok := s[k].(float64); ok {
		return v
	}
	return def
}

func (s slice) strOr(k, def string) string {
	if v, ok := s[k].(string); ok {
		return v
	}
	return def
}

func (s slice) bool(k string) bool {
	v, _ := s[k].(bool)
	return v
}
