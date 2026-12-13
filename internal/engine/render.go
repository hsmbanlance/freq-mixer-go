package engine

import (
	"encoding/binary"
	"math"

	"github.com/qoder/freqmixer/internal/model"
)

// RenderResult 是离线渲染产物：交织立体声 float32，范围 -1..1。
type RenderResult struct {
	Samples []float32
	Frames  int
	Rate    float64
	Peak    float64
}

// RenderMix 把通道状态渲染成 seconds 秒的混音。
// 每次调用都从相位 0、频率=目标值、包络 0 开始，所以同一份状态重复渲染结果一致；
// 反过来说，渲染出来的每一路都是"从头起音"的，包络尾巴不会跨调用残留。
//
// 它是三版逐字节对拍的基准：数值口径全在 mix.go，这里只负责分配缓冲和复位状态。
func RenderMix(chs []model.Channel, audible func(*model.Channel) bool, master, seconds, rate float64) RenderResult {
	frames := int(math.Max(0, math.Round(seconds*rate)))
	left := make([]float32, frames)
	right := make([]float32, frames)
	gain := make([]float32, frames)
	swing := make([]float32, frames)
	voices := map[string]*voice{}

	mixInto(chs, audible, true, frames, rate, voices, left, right, gain, swing)

	out := make([]float32, frames*2)
	peak := 0.0
	shapeOut(left, right, master, frames, out, &peak)
	return RenderResult{Samples: out, Frames: frames, Rate: rate, Peak: peak}
}

// RenderPreset 给 CLI 与单测用的便捷入口：预设里的通道就是完整状态，不必先建 Mixer。
func RenderPreset(id string, seconds, rate float64) (RenderResult, bool) {
	p := model.FindPreset(id)
	if p == nil {
		return RenderResult{}, false
	}
	chs := make([]model.Channel, 0, len(p.Channels))
	m := model.New()
	for i := range p.Channels {
		c, err := m.Add(p.Channels[i].Patch())
		if err != nil {
			break
		}
		chs = append(chs, c.Clone())
	}
	all := func(*model.Channel) bool { return true }
	return RenderMix(chs, all, m.Master, seconds, rate), true
}

// EncodeWav 是标准 44 字节头的 16 位立体声 PCM WAV，与 Godot 的 save_to_wav 产物同格式，
// 也是 CLI `render` 与对拍脚本共同认的容器。
func EncodeWav(res RenderResult) []byte {
	total := res.Frames * 4
	out := make([]byte, 44+total)
	binary.LittleEndian.PutUint32(out[4:], uint32(36+total))
	binary.LittleEndian.PutUint32(out[16:], 16)
	binary.LittleEndian.PutUint16(out[20:], 1)
	binary.LittleEndian.PutUint16(out[22:], 2)
	binary.LittleEndian.PutUint32(out[24:], uint32(res.Rate))
	binary.LittleEndian.PutUint32(out[28:], uint32(res.Rate*4))
	binary.LittleEndian.PutUint16(out[32:], 4)
	binary.LittleEndian.PutUint16(out[34:], 16)
	binary.LittleEndian.PutUint32(out[40:], uint32(total))
	copy(out[0:], "RIFF")
	copy(out[8:], "WAVE")
	copy(out[12:], "fmt ")
	copy(out[36:], "data")

	for i, v := range res.Samples {
		clamped := math.Max(-1, math.Min(1, float64(v)))
		binary.LittleEndian.PutUint16(out[44+i*2:], uint16(int16(int(math.Trunc(clamped*32767)))))
	}
	return out
}
