package music

import (
	"math"
	"sync"
)

// Track 是一段可无缝循环的立体声 PCM：交织 float32，Frames 帧，采样率 Rate。
// 它就是要塞进引擎那一路"外部音频"的东西，和读进来的文件走完全相同的通路。
type Track struct {
	ID      string
	Frames  int
	Seconds float64
	Data    []float32
}

// 归一化目标：留一点余量，主输出那层 tanh 才不会把瞬态压扁。
const peakTarget = 0.92

var builders = map[string]func() *bus{
	"rock":   rock,
	"guoyue": guoyue,
	"voice":  storyteller,
	"bgm":    bgm,
}

// Has 报告这个预设有没有配套的生成音轨。
func Has(id string) bool {
	_, ok := builders[id]
	return ok
}

var (
	mu    sync.Mutex
	cache = map[string]Track{}
)

// For 渲染（并缓存）一段生成音轨。渲染一次要算几十万个样本，
// 预设反复套用与界面重画都不该重算，所以结果留在内存里。
func For(id string) (Track, bool) {
	mu.Lock()
	defer mu.Unlock()
	if t, ok := cache[id]; ok {
		return t, true
	}
	build, ok := builders[id]
	if !ok {
		return Track{}, false
	}
	b := build()
	data := b.out(peakTarget)
	t := Track{ID: id, Frames: b.n, Seconds: float64(b.n) / Rate, Data: data}
	cache[id] = t
	return t, true
}

// ---------- 摇滚：高频吉他 + 低频贝斯 ----------

// rock 是 132 BPM 四小节一循环的 E 小调硬摇滚：底鼓踩 1 与 3 的后半，
// 军鼓落在 2 与 4，八分贝斯托住低频，强力和弦走失真声部、错开九毫秒扫击，
// 高位拨弦只补擦弦瞬态——低频贝斯与高频吉他各占一头，中间让给人声般的位置。
func rock() *bus {
	const bpm = 132.0
	const bars = 4
	bp := 60 / bpm
	bar := bp * 4
	b := newBus(bar * bars)
	g := newRnd(7)
	roots := []float64{28, 28, 31, 33} // E E G A
	for i := 0; i < bars; i++ {
		t0 := float64(i) * bar
		kick(b, t0, 0.95, 168, 46, 0.13, 0, g)
		kick(b, t0+2.5*bp, 0.82, 158, 46, 0.12, 0, g)
		snare(b, t0+bp, 0.68, 0.12, 0, g)
		snare(b, t0+3*bp, 0.74, 0.13, 0, g)
		for h := 0; h < 8; h++ {
			at := t0 + float64(h)*bp/2
			if i%2 == 1 && h == 7 {
				hat(b, at, 0.4, 0.2, -0.25, g)
				continue
			}
			amp := 0.27
			if h%2 == 0 {
				amp = 0.38
			}
			hat(b, at, amp, 0.045, -0.25, g)
		}
		// 贝斯八分连击：低频这一层是整个律动的地基，切到 240Hz 以下才够"厚"。
		root := roots[i] + 12
		acc := []float64{1, 0.55, 0.85, 0.55, 1, 0.7, 0.85, 0.6}
		for n := 0; n < 8; n++ {
			bassNote(b, t0+float64(n)*bp/2, 0.52*acc[n], nt(root), bp*0.44, 0, 240)
		}
		// 吉他：强力和弦换成失真声部，E3-B3-E4 三根弦错开九毫秒扫击。
		// 用拨弦做节奏吉他会闷成木吉他，"高频"那半边根本立不起来。
		for _, at := range []float64{0, 1.5, 2.5} {
			for s, m := range []float64{52, 59, 64} {
				driveNote(b, t0+at*bp+float64(s)*0.009, 0.42, nt(m), bp*0.62,
					-0.35+0.35*float64(s), 5200)
			}
		}
		// 扫弦的空气：两个高把位拨弦只为一记擦弦瞬态，落在 3k 以上。
		for _, at := range []float64{0, 2.5} {
			for _, m := range []float64{76, 83} {
				pluck(b, t0+at*bp, 0.16, nt(m), 0.3, 0.25, 1, g)
			}
		}
		if i >= 2 {
			for n, m := range []float64{64, 67, 71, 67, 76, 71, 67, 64} {
				pluck(b, t0+float64(n)*bp/2+0.02, 0.3, nt(m), 0.6, 0.32, 1, g)
			}
		}
		if i == bars-1 {
			for n, at := range []float64{3, 3.34, 3.67} {
				snare(b, t0+at*bp, 0.48+0.1*float64(n), 0.07, 0.25, g)
			}
		}
	}
	return b
}

// ---------- 中国传统：乐器集中在高频，低频极少 ----------

// guoyue 是 D 宫五声（D E F# A B）的两句民乐：古筝轮指跑动占满中高频，
// 竹笛在右边递旋律，板只点两下，整段只有一记很轻的大鼓铺底——低频刻意留白。
func guoyue() *bus {
	const bpm = 96.0
	const bars = 2
	bp := 60 / bpm
	bar := bp * 4
	b := newBus(bar * bars)
	g := newRnd(23)
	penta := []float64{62, 64, 66, 69, 71, 74, 76, 78, 81, 83}
	for i := 0; i < bars; i++ {
		t0 := float64(i) * bar
		if i == 0 {
			kick(b, t0, 0.2, 112, 74, 0.1, 0, g)
		}
		// 刮奏：十六个音在一拍里往上跑，是古筝最招牌的一下。
		for n := 0; n < 8; n++ {
			pluck(b, t0+float64(n)*bp/8, 0.2, nt(penta[n%len(penta)]+12), 0.9,
				-0.18, 0.95, g)
		}
		// 轮指：三组下行的分解和弦，错开半拍呼吸。
		for n, at := range []float64{1, 2, 3} {
			for m, step := range []int{4, 2, 0, 1, 3} {
				pluck(b, t0+at*bp+float64(m)*bp/5, 0.24, nt(penta[step+3]), 0.9,
					-0.1+0.05*float64(n), 0.85, g)
			}
		}
		// 板：一记短促的高频点击，给这一句打拍子。
		pluck(b, t0+2*bp, 0.22, 1150, 0.06, 0.1, 1, g)
	}
	melody := []struct{ at, dur, m, bend float64 }{
		{1.5, 0.9, 78, 0.965}, {2.4, 0.5, 76, 1}, {2.9, 1.1, 74, 1},
		{4.5, 0.7, 76, 0.97}, {5.2, 0.6, 78, 1}, {5.8, 1.6, 81, 1},
	}
	for _, ph := range melody {
		flute(b, ph.at*bp, 0.34, nt(ph.m), ph.dur*bp, 0.35, ph.bend, g)
	}
	return b
}

// ---------- 纯人声：听书 / 评书 ----------

// vowels 是男声的共振峰表（Hz）。说书腔偏后偏暗，所以 a、o、e 用得多。
var vowels = [][3]float64{
	{730, 1090, 2440}, {570, 840, 2410}, {530, 1840, 2480},
	{270, 2290, 3010}, {300, 870, 2240}, {490, 1900, 2550},
}

// storyteller 合成一段没有词、但一听就是"人在说话"的评书：声门锯齿并行走三个
// 共振峰，每个字前面缀一小段擦音当声母，字与字连成句，句尾音高下坠并拖长。
// 段落之间留气口，最后一句之后是空拍，循环点正好落在这段沉默上。
// 整段十秒：说书本来就该慢，压到六七秒会变成报菜名。
func storyteller() *bus {
	b := newBus(10.0)
	g := newRnd(101)
	at := 0.18
	for p := 0; p < 4; p++ {
		count := 4 + int(float64(g.next())*2.5+2.5) // 4~9 个字一句
		f0 := 116.0 + float64(p)*3
		for s := 0; s < count; s++ {
			last := s == count-1
			dur := 0.16 + 0.09*(1+g.next())/2
			if last {
				dur = 0.34
			}
			// 一句之内音高往上顶，句尾落下来——这就是"说书"的调子。
			pitch := f0 * (1 + 0.05*float64(s))
			if last {
				pitch = f0 * 0.88
			}
			fm := vowels[int(float64(g.next())*3+3)%len(vowels)]
			syllable(b, at, 0.85, pitch, dur, 0, fm, g)
			at += dur + 0.045
		}
		breath(b, at, 0.16, g)
		at += 0.5
	}
	return b
}

// breath 是句间的一口吸气：短促的带通噪声，音量很低，但没有它句子会显得机械。
// 上端收到 3k 以下，否则循环点听感像混进了一台电风扇。
func breath(b *bus, at, dur float64, g *rnd) {
	l, r := split(0)
	n0 := int(at * Rate)
	hp := highpass(1100, 0.7)
	lp := lowpass(2800, 0.7)
	frames := int(dur * Rate)
	for i := 0; i < frames; i++ {
		t := float64(i) / Rate
		s := lp.step(hp.step(g.next())) * math.Sin(math.Pi*t/dur) * 0.09
		b.add(n0+i, s*l, s*r)
	}
}

// ---------- 游戏 BGM：可循环体 ----------

// bgm 是 150 BPM 四小节 A 小调关卡音乐：1/4 占空比方波跑十六分琶音，
// 方波贝斯走八分，三角波在右边递旋律，最后一小节加一记军鼓回原处。
// 小节数是整数，所有音的尾巴都绕回开头，所以它天生就是个环。
func bgm() *bus {
	const bpm = 150.0
	const bars = 4
	bp := 60 / bpm
	bar := bp * 4
	b := newBus(bar * bars)
	g := newRnd(31)
	chords := [][]float64{
		{57, 60, 64, 69}, // Am
		{53, 57, 60, 65}, // F
		{60, 64, 67, 72}, // C
		{55, 59, 62, 67}, // G
	}
	bassRoots := []float64{45, 41, 48, 43}
	for i := 0; i < bars; i++ {
		t0 := float64(i) * bar
		kick(b, t0, 0.5, 150, 72, 0.07, 0, g)
		if i%2 == 1 {
			snare(b, t0+3*bp, 0.4, 0.09, 0, g)
		}
		for n := 0; n < 16; n++ {
			hat(b, t0+float64(n)*bp/4, 0.085, 0.03, -0.4, g)
		}
		ch := chords[i]
		// 琶音上下行各八拍，是 8-bit 音乐最典型的"哒哒哒哒"。
		seq := []int{0, 1, 2, 3, 2, 1, 2, 3}
		for n := 0; n < 16; n++ {
			m := ch[seq[n%8]]
			if n >= 8 {
				m += 12
			}
			pulse(b, t0+float64(n)*bp/4, 0.3, nt(m), bp/4*0.85, -0.15, 0.25)
		}
		for n := 0; n < 8; n++ {
			pulse(b, t0+float64(n)*bp/2, 0.3, nt(bassRoots[i]), bp/2*0.8, 0.1, 0.5)
		}
	}
	melody := []struct{ at, dur, m float64 }{
		{0, 1.5, 81}, {1.5, 1, 79}, {2.5, 1.5, 76}, {4, 1, 77},
		{5, 1.5, 79}, {6.5, 1, 76}, {7.5, 0.5, 74}, {8, 2, 72},
		{10, 1, 76}, {11, 1, 79}, {12, 2, 81}, {14, 1, 79}, {15, 1, 76},
	}
	for _, ph := range melody {
		lead(b, ph.at*bp, 0.38, nt(ph.m), ph.dur*bp, 0.3, 0.006)
	}
	return b
}
