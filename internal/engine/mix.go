package engine

import (
	"math"
	"strconv"

	"github.com/qoder/freqmixer/internal/model"
)

// 混音核：与 Web 版 src/cli/render.ts、Godot 版 FreqMixerModel.generate() 同一套数学。
// 每一步都按 TS 里 Float32Array 的截断方式来，逐字节对拍才有意义。

// voice 是一路通道的连续状态：实时侧长期持有，离线渲染每次新建。
type voice struct {
	mod    model.ModVoice
	phase  float64
	freq   float64
	cursor int
}

func newVoice(c *model.Channel, index int) *voice {
	return &voice{mod: model.NewModVoice(), freq: c.Freq, cursor: model.NoiseStartAt(index)}
}

// mixInto 把一组通道累加进 left/right（交织前的双声道平面），不碰主输出。
// gain/swing 是这一块的调制曲线缓冲，audible 决定这一路是否参与。
func mixInto(chs []model.Channel, audible func(*model.Channel) bool, gate bool,
	frames int, rate float64, voices map[string]*voice,
	left, right []float32, gain, swing []float32) {

	for ci := range chs {
		c := &chs[ci]
		if !audible(c) {
			continue
		}
		v, ok := voices[c.ID]
		if !ok {
			v = newVoice(c, ci)
			voices[c.ID] = v
		}

		g := c.Gain * 0.5
		gl := g * (1 - math.Max(0, c.Pan))
		gr := g * (1 + math.Min(0, c.Pan))
		model.AdvanceModulation(c, gate, frames, rate, &v.mod, gain, swing)

		if model.IsNoise(c.Wave) {
			// 噪声全频带：频率、滑音、相位都不参与，只按游标每帧前进一格。
			// 包络与音量颤音照旧有效——它们本来就不看频率；相位颤音对噪声无从摆起。
			tab := model.NoiseTable(c.Wave)
			cur := v.cursor
			for i := 0; i < frames; i++ {
				s := float64(tab[cur&(model.NoiseTableSize-1)])
				cur++
				left[i] = float32(float64(left[i]) + s*gl*float64(gain[i]))
				right[i] = float32(float64(right[i]) + s*gr*float64(gain[i]))
			}
			v.cursor = cur
			continue
		}

		tab := waveTable(c.Wave, c.Freq, rate)
		target := c.Freq
		tc := 0.008
		if c.Glide {
			tc = 0.12
		}
		k := 1 - math.Exp(-1/(tc*rate))
		phase := v.phase
		freq := v.freq
		offset := c.Phase / model.PhaseMax
		span := model.PhaseSpan(c)
		invRate := 1 / rate

		for i := 0; i < frames; i++ {
			freq += (target - freq) * k
			phase += freq * invRate
			if phase >= 1 {
				phase -= math.Floor(phase)
			}
			// 相位调制：把 LFO 摆值折算成度加到静态相位上，读表指针跟着晃 = 瞬时频率跟着晃。
			off := offset + float64(swing[i])*span/model.PhaseMax
			x := phase - off
			x -= math.Floor(x)
			s := readTable(tab, x)
			left[i] = float32(float64(left[i]) + s*gl*float64(gain[i]))
			right[i] = float32(float64(right[i]) + s*gr*float64(gain[i]))
		}
		v.phase = phase
		v.freq = freq
	}
}

// shapeOut 是主输出那一步：tanh 软限幅同时兼作防爆音的 limiter，与另两版同一个驱动量。
func shapeOut(left, right []float32, master float64, frames int, out []float32, peak *float64) {
	drive := master * 1.4
	for i := 0; i < frames; i++ {
		l := math.Tanh(float64(left[i]) * drive)
		r := math.Tanh(float64(right[i]) * drive)
		if p := math.Abs(l); p > *peak {
			*peak = p
		}
		if p := math.Abs(r); p > *peak {
			*peak = p
		}
		out[i*2] = float32(math.Min(1, math.Max(-1, l)))
		out[i*2+1] = float32(math.Min(1, math.Max(-1, r)))
	}
}

func itoa(v int) string { return strconv.Itoa(v) }
