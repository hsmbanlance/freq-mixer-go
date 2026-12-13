package engine

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/qoder/freqmixer/internal/model"
)

// 逐字节对拍：Web 版 renderMix 的产物由 tools/gen.mjs 落进 web-constants.json，
// 这里用同一份状态渲染，头尾样本与全样本绝对值和都必须分毫不差。

type renderCase struct {
	Frames int     `json:"frames"`
	Rate   float64 `json:"rate"`
	Head   []int   `json:"head"`
	Tail   []int   `json:"tail"`
	AbsSum float64 `json:"absSum"`
	Peak   float64 `json:"peak"`
}

func loadRenderCases(t *testing.T) map[string]renderCase {
	t.Helper()
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("读不到对拍基线（先跑 node tools/gen.mjs）: %v", err)
	}
	var doc struct {
		Render map[string]renderCase `json:"render"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("基线解析失败: %v", err)
	}
	return doc.Render
}

const fixturePath = "../model/testdata/web-constants.json"

func channelsOf(t *testing.T, id string) ([]model.Channel, float64) {
	t.Helper()
	p := model.FindPreset(id)
	if p == nil {
		t.Fatalf("没有预设 %s", id)
	}
	m := model.New()
	for i := range p.Channels {
		if _, err := m.Add(p.Channels[i].Patch()); err != nil {
			t.Fatal(err)
		}
	}
	chs := make([]model.Channel, 0, m.Size())
	for _, c := range m.Channels() {
		chs = append(chs, c.Clone())
	}
	return chs, m.Master
}

func TestRenderByteParity(t *testing.T) {
	cases := loadRenderCases(t)
	for _, id := range []string{"a440", "phase", "rock", "bgm", "voice"} {
		want, ok := cases[id]
		if !ok {
			t.Fatalf("基线里没有 %s 的渲染结果", id)
		}
		chs, master := channelsOf(t, id)
		got := RenderMix(chs, func(*model.Channel) bool { return true }, master, 0.25, 48000)
		wav := EncodeWav(got)

		ints := make([]int, 0, len(got.Samples))
		for i := 44; i < len(wav); i += 2 {
			v := int(int16(u16(wav, i)))
			ints = append(ints, v)
		}
		if len(ints) != want.Frames*2 {
			t.Fatalf("%s 样本数 %d, 期望 %d", id, len(ints), want.Frames*2)
		}
		sum := 0.0
		for _, v := range ints {
			sum += math.Abs(float64(v))
		}
		if sum != want.AbsSum {
			t.Errorf("%s 全样本绝对值和 = %v, Web 版 %v —— 混音数学漂了", id, sum, want.AbsSum)
		}
		for i := range want.Head {
			if ints[i] != want.Head[i] {
				t.Errorf("%s 第 %d 个样本 = %d, Web 版 %d", id, i, ints[i], want.Head[i])
				break
			}
		}
		tail := ints[len(ints)-len(want.Tail):]
		for i := range want.Tail {
			if tail[i] != want.Tail[i] {
				t.Errorf("%s 尾部第 %d 个样本 = %d, Web 版 %d", id, i, tail[i], want.Tail[i])
				break
			}
		}
		if !almost(got.Peak, want.Peak) {
			t.Errorf("%s peak = %v, Web 版 %v", id, got.Peak, want.Peak)
		}
	}
}

func almost(a, b float64) bool { return math.Abs(a-b) < 1e-12 }

func u16(b []byte, i int) uint16 { return uint16(b[i]) | uint16(b[i+1])<<8 }

func TestWavHeader(t *testing.T) {
	chs, master := channelsOf(t, "a440")
	res := RenderMix(chs, func(*model.Channel) bool { return true }, master, 0.01, 48000)
	wav := EncodeWav(res)
	if string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		t.Fatal("不是 RIFF/WAVE")
	}
	if got := u16(wav, 22); got != 2 {
		t.Errorf("声道数 = %d", got)
	}
	if got := u16(wav, 34); got != 16 {
		t.Errorf("位深 = %d", got)
	}
	if got := int(u16(wav, 24)) | int(u16(wav, 26))<<16; got != 48000 {
		t.Errorf("采样率 = %d", got)
	}
	if want := 44 + res.Frames*4; len(wav) != want {
		t.Errorf("文件长 %d, 期望 %d", len(wav), want)
	}
	if res.Frames != 480 {
		t.Errorf("0.01s @48k = %d 帧", res.Frames)
	}
}

// 静音预设不该炸出电平，主输出为 0 时整段都是 0。
func TestRenderSilence(t *testing.T) {
	chs, master := channelsOf(t, "silence")
	for i := range chs {
		chs[i].On = false
	}
	res := RenderMix(chs, func(c *model.Channel) bool { return c.On }, master, 0.05, 48000)
	for _, v := range res.Samples {
		if v != 0 {
			t.Fatalf("可听判定失败，出现非零样本 %v", v)
		}
	}
}

// 分块渲染与整段渲染必须走出同一条曲线，否则包络会随缓冲大小变形。
func TestRenderChunking(t *testing.T) {
	chs, master := channelsOf(t, "bgm")
	whole := RenderMix(chs, func(*model.Channel) bool { return true }, master, 0.2, 48000)

	rate := 48000.0
	frames := int(math.Round(0.2 * rate))
	left := make([]float32, frames)
	right := make([]float32, frames)
	gain := make([]float32, 2048)
	swing := make([]float32, 2048)
	voices := map[string]*voice{}
	for off := 0; off < frames; off += 2048 {
		n := 2048
		if off+n > frames {
			n = frames - off
		}
		mixInto(chs, func(*model.Channel) bool { return true }, true, n, rate, voices,
			left[off:off+n], right[off:off+n], gain[:n], swing[:n])
	}
	out := make([]float32, frames*2)
	peak := 0.0
	shapeOut(left, right, master, frames, out, &peak)
	for i := range out {
		if out[i] != whole.Samples[i] {
			t.Fatalf("第 %d 个样本分块后变了: %v vs %v", i, out[i], whole.Samples[i])
		}
	}
}
