// Package music 是四段"成品音乐"的程序化合成器：摇滚、民乐、说书、游戏 BGM。
//
// 预设里那些振荡器通道只是频谱近似——把和弦摊成几路正弦，听感上仍然是电子音。
// 这一层按小节排音符、按物理模型算样本：拨弦走 Karplus-Strong，底鼓走频率下扫，
// 人声走共振峰并联通带通，产出可无缝循环的立体声 PCM，再作为一路外部音频垫底。
//
// 全部样本由代码现算：不夹带任何采样文件，所以既没有版权，也没有协议负担，
// 四个平台的产物是同一个确定性算法的结果。
package music

import "math"

// Rate 与引擎的实时口径一致，省掉一次重采样。
const Rate = 48000

// bus 是平面双声道累加缓冲。写入按下标取模，音符的尾巴因此绕回开头，
// 循环点在数学上就是连续的，不需要交叉淡化去遮。
type bus struct {
	n int
	l []float64
	r []float64
}

func newBus(seconds float64) *bus {
	n := int(seconds * Rate)
	if n < 1 {
		n = 1
	}
	return &bus{n: n, l: make([]float64, n), r: make([]float64, n)}
}

func (b *bus) add(i int, l, r float64) {
	i %= b.n
	if i < 0 {
		i += b.n
	}
	b.l[i] += l
	b.r[i] += r
}

// span 把一个音的帧数裁到不超过整段长度：取模写入会把超出部分绕回开头再叠一遍，
// 循环越长这个错误越难听出来。
func (b *bus) span(frames int) int {
	switch {
	case frames > b.n:
		return b.n
	case frames < 1:
		return 1
	}
	return frames
}

// out 把整段归一化到 target 峰值并交织成 float32。
// 归一化放在最后统一做，编排时就不用惦记"这几路加起来会不会削顶"。
func (b *bus) out(target float64) []float32 {
	peak := 0.0
	for i := 0; i < b.n; i++ {
		if v := math.Abs(b.l[i]); v > peak {
			peak = v
		}
		if v := math.Abs(b.r[i]); v > peak {
			peak = v
		}
	}
	k := 1.0
	if peak > 1e-6 {
		k = target / peak
	}
	out := make([]float32, b.n*2)
	for i := 0; i < b.n; i++ {
		out[2*i] = float32(b.l[i] * k)
		out[2*i+1] = float32(b.r[i] * k)
	}
	return out
}

// rnd 是确定性的 xorshift64*。同一份编排必须逐样本重放，
// 否则循环听感、测试断言与三版对拍都会随进程漂移。
type rnd struct{ s uint64 }

func newRnd(seed uint64) *rnd {
	return &rnd{s: seed*6364136223846793005 + 1442695040888963407 | 1}
}

// next 返回 -1..1。
func (g *rnd) next() float64 {
	g.s ^= g.s >> 12
	g.s ^= g.s << 25
	g.s ^= g.s >> 27
	v := g.s * 2685821657736338717
	return float64(v>>11)/float64(1<<53)*2 - 1
}

// split 与引擎同口径的线性声像：-1 全左、+1 全右。
func split(p float64) (float64, float64) {
	return 1 - math.Max(0, p), 1 + math.Min(0, p)
}

// nt 把 MIDI 音高号折成频率，A4=69=440Hz。编排表里写音高号比写 Hz 好读得多。
func nt(m float64) float64 {
	return 440 * math.Pow(2, (m-69)/12)
}

// ---------- 滤波 ----------

// biquad 是 RBJ  Cookbook 双二阶，系数已按 a0 归一。
type biquad struct {
	b0, b1, b2, a1, a2 float64
	x1, x2, y1, y2     float64
}

func safe(f float64) float64 {
	return math.Min(math.Max(f, 12), Rate*0.45)
}

func norm(b0, b1, b2, a0, a1, a2 float64) biquad {
	return biquad{b0: b0 / a0, b1: b1 / a0, b2: b2 / a0, a1: a1 / a0, a2: a2 / a0}
}

func lowpass(f0, q float64) biquad {
	w := 2 * math.Pi * safe(f0) / Rate
	a := math.Sin(w) / (2 * q)
	c := math.Cos(w)
	return norm((1-c)/2, 1-c, (1-c)/2, 1+a, -2*c, 1-a)
}

func highpass(f0, q float64) biquad {
	w := 2 * math.Pi * safe(f0) / Rate
	a := math.Sin(w) / (2 * q)
	c := math.Cos(w)
	return norm((1+c)/2, -(1 + c), (1+c)/2, 1+a, -2*c, 1-a)
}

// bandpass 是等峰值增益型：中心频率上大致 0dB，正适合当共振峰与弦体。
func bandpass(f0, q float64) biquad {
	w := 2 * math.Pi * safe(f0) / Rate
	a := math.Sin(w) / (2 * q)
	c := math.Cos(w)
	return norm(a, 0, -a, 1+a, -2*c, 1-a)
}

func (f *biquad) step(x float64) float64 {
	y := f.b0*x + f.b1*f.x1 + f.b2*f.x2 - f.a1*f.y1 - f.a2*f.y2
	f.x2, f.x1 = f.x1, x
	f.y2, f.y1 = f.y1, y
	return y
}

// ---------- 乐器 ----------

// kick 底鼓：正弦频率从 f0 指数下扫到 f1，前 6ms 叠一段噪声当拍面的"啪"。
// 频率下扫是这一件打击乐的全部特征，没有它就只是个低音正弦。
func kick(b *bus, at, amp, f0, f1, decay, pan float64, g *rnd) {
	l, r := split(pan)
	n0 := int(at * Rate)
	dur := b.span(int((decay*4 + 0.05) * Rate))
	ph := 0.0
	for i := 0; i < dur; i++ {
		t := float64(i) / Rate
		f := f1 + (f0-f1)*math.Exp(-t/0.026)
		ph += f / Rate
		ph -= math.Floor(ph)
		s := math.Sin(2*math.Pi*ph) * math.Exp(-t/decay)
		if t < 0.006 {
			s += g.next() * 0.55 * (1 - t/0.006)
		}
		s *= amp
		b.add(n0+i, s*l, s*r)
	}
}

// snare 军鼓：噪声过带通当响弦，叠两下快速衰减的音高当鼓腔，尾巴留一点嘶声。
func snare(b *bus, at, amp, decay, pan float64, g *rnd) {
	l, r := split(pan)
	n0 := int(at * Rate)
	bp := bandpass(1900, 0.8)
	hp := highpass(5200, 0.7)
	dur := b.span(int((decay*4 + 0.06) * Rate))
	for i := 0; i < dur; i++ {
		t := float64(i) / Rate
		n := g.next()
		s := bp.step(n)*math.Exp(-t/decay) +
			hp.step(n)*0.3*math.Exp(-t/(decay*0.55)) +
			(math.Sin(2*math.Pi*190*t)*0.45+math.Sin(2*math.Pi*255*t)*0.28)*math.Exp(-t/0.032)
		s *= amp
		b.add(n0+i, s*l, s*r)
	}
}

// hat 踩镲：噪声过高通 + 一个高频带通提亮，衰减几十毫秒就是闭镲，两百毫秒是开镲。
func hat(b *bus, at, amp, decay, pan float64, g *rnd) {
	l, r := split(pan)
	n0 := int(at * Rate)
	hp := highpass(7200, 0.7)
	bp := bandpass(10500, 1.4)
	dur := b.span(int((decay*4 + 0.02) * Rate))
	for i := 0; i < dur; i++ {
		t := float64(i) / Rate
		n := g.next()
		s := (hp.step(n)*0.55 + bp.step(n)*0.6) * math.Exp(-t/decay) * amp
		b.add(n0+i, s*l, s*r)
	}
}

// pluck 拨弦：Karplus-Strong——噪声激励灌进一条 N 拍延迟线，每绕一圈做一次
// 低通平均，弦的衰减与"越往高音越先闷掉"都由物理自己长出来。
// decay 是包络时间常数，bright 决定激励噪声的截止（0 像缠弦，1 像钢丝）。
func pluck(b *bus, at, amp, freq, decay, pan, bright float64, g *rnd) {
	n := int(Rate/freq + 0.5)
	if n < 3 {
		n = 3
	}
	damp := math.Exp(-1 / math.Max(0.03, decay*Rate))
	line := make([]float64, n)
	lp := lowpass(freq*(1+9*bright), 0.7)
	for i := range line {
		line[i] = lp.step(g.next())
	}
	l, r := split(pan)
	n0 := int(at * Rate)
	frames := b.span(int(decay * 5 * Rate))
	if frames < n+1 {
		frames = n + 1
	}
	pos := 0
	for i := 0; i < frames; i++ {
		nxt := pos + 1
		if nxt >= n {
			nxt = 0
		}
		v := damp * 0.5 * (line[pos] + line[nxt])
		line[pos] = v
		pos = nxt
		s := v * amp
		b.add(n0+i, s*l, s*r)
	}
}

// bassNote 贝斯：锯齿过一低通再压一层 tanh 当过载，起音 6ms、收尾 30ms。
func bassNote(b *bus, at, amp, freq, dur, pan, cut float64) {
	l, r := split(pan)
	n0 := int(at * Rate)
	lp := lowpass(cut, 0.8)
	frames := b.span(int(dur * Rate))
	rel := int(0.03 * Rate)
	ph := 0.0
	for i := 0; i < frames; i++ {
		t := float64(i) / Rate
		ph += freq / Rate
		ph -= math.Floor(ph)
		s := lp.step(2*ph - 1)
		s = math.Tanh(s * 2.2)
		env := math.Min(1, t/0.006)
		if left := frames - i; left < rel {
			env *= float64(left) / float64(rel)
		}
		s *= env * amp
		b.add(n0+i, s*l, s*r)
	}
}

// driveNote 失真电吉他：锯齿过 tanh 饱和，两路轻微失谐当合唱，末尾一刀高通
// 铲掉与贝斯打架的隆隆。摇滚那层"高频吉他"来自谐波堆到 2k-5k，而不是把基音弹高，
// 所以这里保住了大量奇次谐波——拨弦模型给不了这种持续的上半区。
func driveNote(b *bus, at, amp, freq, dur, pan, cut float64) {
	l, r := split(pan)
	n0 := int(at * Rate)
	lp := lowpass(cut, 0.8)
	hp := highpass(190, 0.7)
	frames := b.span(int(dur * Rate))
	rel := int(0.035 * Rate)
	ph1, ph2 := 0.0, 0.0
	for i := 0; i < frames; i++ {
		t := float64(i) / Rate
		ph1 += freq / Rate
		ph2 += freq * 1.005 / Rate
		ph1 -= math.Floor(ph1)
		ph2 -= math.Floor(ph2)
		s := math.Tanh(3.0*(2*ph1-1)) + 0.65*math.Tanh(3.0*(2*ph2-1))
		s = hp.step(lp.step(s))
		env := math.Min(1, t/0.004)
		if left := frames - i; left < rel {
			env *= float64(left) / float64(rel)
		}
		s *= env * amp * 0.5
		b.add(n0+i, s*l, s*r)
	}
}

// pulse 方波：游戏音源的原色。duty 越窄越鼻音，末了过一低通收住毛刺。
func pulse(b *bus, at, amp, freq, dur, pan, duty float64) {
	l, r := split(pan)
	n0 := int(at * Rate)
	lp := lowpass(7000, 0.7)
	frames := b.span(int(dur * Rate))
	rel := int(0.02 * Rate)
	ph := 0.0
	for i := 0; i < frames; i++ {
		t := float64(i) / Rate
		ph += freq / Rate
		ph -= math.Floor(ph)
		s := -1.0
		if ph < duty {
			s = 1.0
		}
		env := math.Min(1, t/0.004)
		if left := frames - i; left < rel {
			env *= float64(left) / float64(rel)
		}
		s = lp.step(s) * env * amp
		b.add(n0+i, s*l, s*r)
	}
}

// lead 主音：三角波加颤音，比脉冲波更像"有人在吹"，用来给 BGM 递旋律。
func lead(b *bus, at, amp, freq, dur, pan, vib float64) {
	l, r := split(pan)
	n0 := int(at * Rate)
	lp := lowpass(5200, 0.7)
	frames := b.span(int(dur * Rate))
	ph := 0.0
	for i := 0; i < frames; i++ {
		t := float64(i) / Rate
		f := freq * (1 + vib*math.Sin(2*math.Pi*5.6*t)*math.Min(1, t/0.18))
		ph += f / Rate
		ph -= math.Floor(ph)
		s := lp.step(1 - 4*math.Abs(ph-0.5))
		env := math.Min(1, t/0.02) * math.Exp(-t/math.Max(dur*0.7, 0.05))
		s *= env * amp
		b.add(n0+i, s*l, s*r)
	}
}

// flute 竹笛：基音加一点二次泛音，起音从下方滑上来并带一段气声，站定后上颤音。
// 气声是这件乐器的"呼吸"，去掉它就只剩一支音叉。
func flute(b *bus, at, amp, freq, dur, pan, bend float64, g *rnd) {
	l, r := split(pan)
	n0 := int(at * Rate)
	hp := highpass(1800, 0.7)
	frames := b.span(int(dur * Rate))
	ph := 0.0
	ph2 := 0.0
	ph3 := 0.0
	for i := 0; i < frames; i++ {
		t := float64(i) / Rate
		f := freq * (bend + (1-bend)*math.Min(1, t/0.07)) *
			(1 + 0.009*math.Sin(2*math.Pi*5.4*t)*math.Min(1, math.Max(0, t-0.12)/0.2))
		ph += f / Rate
		ph -= math.Floor(ph)
		ph2 += 2 * f / Rate
		ph2 -= math.Floor(ph2)
		ph3 += 3 * f / Rate
		ph3 -= math.Floor(ph3)
		s := math.Sin(2*math.Pi*ph) + 0.22*math.Sin(2*math.Pi*ph2) +
			0.07*math.Sin(2*math.Pi*ph3)
		s += hp.step(g.next()) * 0.05
		env := math.Min(1, t/0.06) * math.Exp(-t/math.Max(dur*0.85, 0.08))
		if left := frames - i; left < int(0.07*Rate) {
			env *= float64(left) / float64(int(0.07*Rate))
		}
		s *= env * amp
		b.add(n0+i, s*l, s*r)
	}
}

// syllable 说书的"一个字"：锯齿当声门波并行走三个共振峰带通，起头叠一小段
// 擦音当声母。三个共振峰的频率就决定这是 a、o、e、i 还是 u。
func syllable(b *bus, at, amp, f0, dur, pan float64, fm [3]float64, g *rnd) {
	l, r := split(pan)
	n0 := int(at * Rate)
	f1 := bandpass(fm[0], 6)
	f2 := bandpass(fm[1], 9)
	f3 := bandpass(fm[2], 12)
	fr := highpass(2400, 0.7)
	frLP := lowpass(6500, 0.7)
	frames := b.span(int(dur * Rate))
	atk := int(0.025 * Rate)
	rel := int(0.05 * Rate)
	cons := int(0.022 * Rate)
	ph := 0.0
	for i := 0; i < frames; i++ {
		t := float64(i) / Rate
		// 声带张力撑不住，一个字里音高会往下掉；句尾掉得更明显。
		f := f0 * (1 - 0.10*t/math.Max(dur, 0.05))
		ph += f / Rate
		ph -= math.Floor(ph)
		src := 2*ph - 1
		vowel := f1.step(src) + 0.5*f2.step(src) + 0.26*f3.step(src) + 0.14*src
		env := math.Min(1, float64(i)/float64(atk))
		if left := frames - i; left < rel {
			env *= float64(left) / float64(rel)
		}
		s := vowel * env
		if i < cons {
			s += frLP.step(fr.step(g.next())) * 0.32 * float64(cons-i) / float64(cons)
		}
		s *= amp
		b.add(n0+i, s*l, s*r)
	}
}
