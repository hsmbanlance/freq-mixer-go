package model

import "math"

// 逐帧调制（LFO + ADSR）。与 Web 版 src/model/modulation.ts、Godot 版
// FreqMixerModel._modulate() 逐条同构：离线渲染的样本要跨三版逐字节对拍。
//
// 三条纪律：
//   - 递推是逐帧的、状态存在调用方给的 Voice 里，所以"每块 1024 帧"与"一整块 48000 帧"
//     走出同一条曲线，包络不因分块大小变形。
//   - 段末用"到时间就走"而不是"到位就走"：指数趋近永远到不了终点。时间常数取 时长/4，
//     段末正好走到约 98%，剩下的两成交给下一段继续抹。
//   - 默认值（三段 0 秒、sustain 1、LFO 关）走 HasModulation 那条捷径，曲线恒为 1.0。
const (
	LFOTableSize = 512

	EnvIdle = iota
	EnvAttack
	EnvDecay
	EnvSustain
	EnvRelease
)

// LFOSample 读的是定长正弦表而非 math.Sin：三版的 sin 差 1 ulp 双精度时，
// 落进 float32 累加器仍可能翻一个 bit，逐字节对拍就红。
var lfoTable []float32

func LFOCurve() []float32 {
	if lfoTable != nil {
		return lfoTable
	}
	t := make([]float32, LFOTableSize)
	for i := range t {
		t[i] = float32(math.Sin(2 * math.Pi * float64(i) / LFOTableSize))
	}
	lfoTable = t
	return t
}

// LFOSample 按相位 0..1 线性插值读数，表尾绕回表头。
func LFOSample(tab []float32, phase float64) float64 {
	idx := phase * LFOTableSize
	i0 := int(math.Trunc(idx)) & (LFOTableSize - 1)
	frac := idx - float64(i0)
	return float64(tab[i0])*(1-frac) + float64(tab[(i0+1)&(LFOTableSize-1)])*frac
}

// ModVoice 是一路通道的调制状态。渲染每次都新建，实时通路长期持有。
type ModVoice struct {
	Stage int
	Level float64
	Time  float64
	LFO   float64
}

func NewModVoice() ModVoice { return ModVoice{Stage: EnvIdle} }

// StageK 是段落的逐帧趋近系数；时长 0 直接返回 1（当帧到位）。
func StageK(dur, sampleRate float64) float64 {
	if dur <= 0 {
		return 1
	}
	return 1 - math.Exp(-4/(dur*sampleRate))
}

func HasModulation(c *Channel) bool {
	if c.Attack > 0 || c.Decay > 0 {
		return true
	}
	if c.Release > 0 || c.Sustain < 1 {
		return true
	}
	return c.LFO > 0 && c.Depth > 0
}

// PhaseSpan 是 LFO 摆到相位上的幅度（度）。不是相位目标或没开调制就是 0。
func PhaseSpan(c *Channel) float64 {
	if c.LFO <= 0 || c.Depth <= 0 {
		return 0
	}
	if c.Target == TargetPhase {
		return LFOPhaseDeg * c.Depth
	}
	return 0
}

// AdvanceModulation 把一整块的调制摊成两条曲线：gain 是逐帧增益倍率，swing 是 LFO 摆值。
// 状态写回 v。顺序与另两版一致——"先推进计时再取用"决定起音的第一帧有没有电平。
// 曲线落进 float32 而非 float64：TS 侧调用方给的是 Float32Array，对拍要连这层截断一起复现。
func AdvanceModulation(c *Channel, gate bool, frames int, sampleRate float64, v *ModVoice, gain, swing []float32) {
	if !HasModulation(c) {
		for i := 0; i < frames; i++ {
			gain[i] = 1
			swing[i] = 0
		}
		v.Stage = EnvIdle
		v.Level = 0
		if gate {
			v.Level = 1
		}
		v.Time = 0
		v.LFO = 0
		return
	}

	attack, decay, sustain, release := c.Attack, c.Decay, c.Sustain, c.Release
	ka := StageK(attack, sampleRate)
	kd := StageK(decay, sampleRate)
	kr := StageK(release, sampleRate)
	stage, level, spent := v.Stage, v.Level, v.Time
	// 重新起音从当前电平往上爬（而不是先归零），上一次收尾没走干净也不会闪一下。
	if gate {
		if stage == EnvIdle {
			stage = EnvAttack
			spent = 0
		}
	} else if stage != EnvRelease {
		stage = EnvRelease
		spent = 0
	}

	depth, rate := c.Depth, c.LFO
	lfoOn := depth > 0 && rate > 0
	toAmp := lfoOn && c.Target == TargetAmp
	tab := LFOCurve()
	lph := v.LFO
	invRate := 1 / sampleRate
	lfoStep := 0.0
	if lfoOn {
		lfoStep = rate * invRate
	}

	for i := 0; i < frames; i++ {
		sw := 0.0
		if lfoOn {
			sw = LFOSample(tab, lph)
			lph += lfoStep
			if lph >= 1 {
				lph -= math.Floor(lph)
			}
		}
		swing[i] = float32(sw)
		spent += invRate
		switch stage {
		case EnvAttack:
			level += (1 - level) * ka
			if spent >= attack {
				stage = EnvDecay
				spent = 0
			}
		case EnvDecay:
			// 衰减段与保持段同一个递推，段尾不会"啪"地跳到 sustain 值上。
			level += (sustain - level) * kd
			if spent >= decay {
				stage = EnvSustain
			}
		case EnvSustain:
			level += (sustain - level) * kd
		case EnvRelease:
			level += (0 - level) * kr
			if spent >= release {
				level = 0
				stage = EnvIdle
			}
		}
		mul := level
		if toAmp {
			// 只在 (1-depth)..1 之间摆，绝不越过原增益，颤音就不会把主输出的 tanh 推得更狠。
			mul = level * (1 - depth*(0.5-0.5*sw))
		}
		gain[i] = float32(mul)
	}

	v.Stage, v.Level, v.Time = stage, level, spent
	if lfoOn {
		v.LFO = lph
	}
}
