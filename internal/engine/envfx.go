package engine

import (
	"math"

	"github.com/qoder/freqmixer/internal/model"
)

// 环境仿真链：与 Godot 版 mixer_environment_fx.gd 同一个次序
//
//	高通 → 低通 → 分立回声 → 混响 → 软限幅
//
// Web 侧的对应物是 ConvolverNode（同一份 IR 采样）加 DynamicsCompressor。
// MyGo 的 audio 包只有音量/声像/变速，没有滤波与混响节点，所以这里按同一条链自己实现：
// 一阶高通、二阶低通、延迟抽头、Freeverb 型混响、带拐点的软限幅。
// 听感与另两版一致，但不宣称逐样本相同——那是 dry 混音（mix.go）才有的口径。

const tapMaxMs = 1500.0

type onePole struct {
	a, x1, y1 float64
}

// setHighpass 一阶差分近似：只压低频浑浊，斜率约 12 dB/oct，与 Godot 侧 HP 同阶。
func (o *onePole) setHighpass(hz, rate float64) {
	o.a = math.Exp(-2 * math.Pi * clampF(hz, 1, rate*0.45) / rate)
	o.reset()
}

func (o *onePole) reset() { o.x1, o.y1 = 0, 0 }

func (o *onePole) step(x float64) float64 {
	y := x - o.x1 + o.a*o.y1
	o.x1, o.y1 = x, y
	return y
}

type biquad struct {
	x1, x2, y1, y2 float64
	b0, b1, b2     float64
	a1, a2         float64
}

// setLowpass 双二阶 Butterworth（Q=1/√2）：高频空气吸收，约 18 dB/oct。
func (b *biquad) setLowpass(hz, rate float64) {
	w := 2 * math.Pi * clampF(hz, 10, rate*0.45) / rate
	cw := math.Cos(w)
	alpha := math.Sin(w) / math.Sqrt2
	n := 1 + alpha
	b.b0 = (1 - cw) / 2 / n
	b.b1 = (1 - cw) / n
	b.b2 = b.b0
	b.a1 = -2 * cw / n
	b.a2 = (1 - alpha) / n
	b.reset()
}

func (b *biquad) reset() { b.x1, b.x2, b.y1, b.y2 = 0, 0, 0, 0 }

func (b *biquad) step(x float64) float64 {
	y := b.b0*x + b.b1*b.x1 + b.b2*b.x2 - b.a1*b.y1 - b.a2*b.y2
	b.x2, b.x1 = b.x1, x
	b.y2, b.y1 = b.y1, y
	return y
}

// comb 是带阻尼的一阶反馈延迟。反馈系数按 RT60 反推：
// 要在 rt60 秒里衰减 60 dB，每绕表一圈就得乘 10^(-3·圈时长/rt60)。
type comb struct {
	buf     []float32
	idx     int
	damp    float64
	damp1   float64
	feedbck float64
	store   float64
}

func newComb(size int, rt60, damp, rate float64) *comb {
	if size < 16 {
		size = 16
	}
	passes := float64(size) / rate
	fb := math.Pow(10, -3*passes/math.Max(rt60, 0.01))
	return &comb{buf: make([]float32, size), damp: damp, damp1: 1 - damp, feedbck: fb}
}

func (c *comb) step(x float64) float64 {
	y := float64(c.buf[c.idx])
	c.store = y*c.damp1 + c.store*c.damp // 阻尼：高频先掉，尾巴留低频
	c.buf[c.idx] = float32(x + c.store*c.feedbck)
	c.idx++
	if c.idx >= len(c.buf) {
		c.idx = 0
	}
	return y
}

type allpass struct {
	buf     []float32
	idx     int
	feedbck float64
}

func newAllpass(size int) *allpass {
	if size < 8 {
		size = 8
	}
	return &allpass{buf: make([]float32, size), feedbck: 0.5}
}

func (a *allpass) step(x float64) float64 {
	out := float64(a.buf[a.idx])
	y := -x + out
	a.buf[a.idx] = float32(x + out*a.feedbck)
	a.idx++
	if a.idx >= len(a.buf) {
		a.idx = 0
	}
	return y
}

type tapDelay struct {
	buf    []float32
	idx    int
	frames int
	gain   float64
	pan    float64
}

func (t *tapDelay) push(x float64) float64 {
	t.buf[t.idx] = float32(x)
	i := t.idx - t.frames
	if i < 0 {
		i += len(t.buf)
	}
	t.idx++
	if t.idx >= len(t.buf) {
		t.idx = 0
	}
	return float64(t.buf[i]) * t.gain
}

// Freeverb 的表长（44.1 kHz 口径），按当前采样率等比缩放。
var combTuning = [8]float64{1557, 1617, 1477, 1422, 1491, 1547, 1421, 1371}
var allpassTuning = [4]float64{225, 556, 441, 341}
var combSpread = [8]float64{0, 23, 0, 23, 0, 23, 0, 23}

// envFX 是一整套空间处理，持有跨块的状态。
type envFX struct {
	key    string
	amount float64
	wet    float64
	live   bool

	hp     [2]onePole
	lp     [2]biquad
	taps   []*tapDelay
	tapBuf [2][]float32
	combs  [8]*comb
	allps  [4]*allpass
	skip   int
}

func newEnvFX() *envFX { return &envFX{key: "bypass"} }

// Configure 换档或改强度时重建：状态清零，旧档的尾巴不会漏进新档。
func (e *envFX) Configure(spec model.EnvSpec, amount, rate float64) {
	e.key = spec.Key
	e.amount = clampF(amount, 0, 1)
	e.wet = model.WetLevel(spec, e.amount)
	e.live = spec.Key != "bypass" && e.amount > 0 && e.wet > 0
	e.taps = nil
	if !e.live {
		return
	}

	for i := range e.hp {
		e.hp[i].setHighpass(spec.HpHz, rate)
	}
	for i := range e.lp {
		e.lp[i].setLowpass(spec.LpHz, rate)
	}

	for _, tp := range spec.Taps {
		frames := int(math.Round(clampF(tp.Ms, 0, tapMaxMs) / 1000 * rate))
		if frames < 1 {
			frames = 1
		}
		e.taps = append(e.taps, &tapDelay{
			buf:    make([]float32, frames+1),
			frames: frames,
			gain:   dbToLin(model.TapLevelDB(tp.DB, e.amount)),
			pan:    tp.Pan,
		})
	}

	damp := 0.2 + 0.28*model.RoomSizeFor(spec.Rt60)
	scale := rate / 44100.0
	rt := math.Max(spec.Rt60, 0.05)
	for i, base := range combTuning {
		size := int(math.Round((base + combSpread[i]) * scale * (0.5 + rt/3.4)))
		e.combs[i] = newComb(size, rt, damp, rate)
	}
	for i, base := range allpassTuning {
		e.allps[i] = newAllpass(int(math.Round(base*scale)) + 5)
	}
	// 预延迟：直达声之前先静音这么久，空间才"大"得开。
	e.skip = int(math.Round(spec.PreDelayMs / 1000 * rate))
}

// Process 就地处理一整块：dry 是直达声，wet 是混响送量，两者按档位强度线性混合。
func (e *envFX) Process(left, right []float32, frames int) {
	if !e.live {
		return
	}
	for i := 0; i < frames; i++ {
		l := e.lp[0].step(e.hp[0].step(float64(left[i])))
		r := e.lp[1].step(e.hp[1].step(float64(right[i])))

		if e.skip > 0 {
			e.skip--
			left[i] = 0
			right[i] = 0
			continue
		}

		dryL, dryR := l, r
		for _, t := range e.taps {
			echo := t.push(dryL+dryR) * 0.5
			l += echo * (1 - maxF(0, t.pan))
			r += echo * (1 + minF(0, t.pan))
		}

		wl, wr := e.reverb((l + r) * 0.5)
		outL := dryL*(1-e.wet) + wl*e.wet
		outR := dryR*(1-e.wet) + wr*e.wet
		left[i] = float32(softLimit(outL))
		right[i] = float32(softLimit(outR))
	}
}

// reverb：8 条并联 comb（左右错开取偶/奇）串 2 条 allpass，标准 Freeverb 拓扑。
func (e *envFX) reverb(in float64) (float64, float64) {
	var l, r float64
	for i, c := range e.combs {
		v := c.step(in)
		if i%2 == 0 {
			l += v
		} else {
			r += v
		}
	}
	l = e.allps[0].step(e.allps[1].step(l))
	r = e.allps[2].step(e.allps[3].step(r))
	return l * 0.014, r * 0.014
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func minF(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func dbToLin(db float64) float64 { return math.Pow(10, db/20) }

// softLimit 保留 0.9 以下的原值不动，只把溢出部分压进 0.9..1.0：
// 混响尾巴叠加时不炸，又不像整段 tanh 那样把干净信号一起变闷。
func softLimit(x float64) float64 {
	const knee = 0.9
	a := math.Abs(x)
	if a <= knee {
		return x
	}
	s := 1.0
	if x < 0 {
		s = -1
	}
	return s * (knee + (1-knee)*math.Tanh((a-knee)/(1-knee)))
}
