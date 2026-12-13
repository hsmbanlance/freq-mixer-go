package music

import (
	"math"
	"testing"
)

// 听不见就得靠数字说话：这几条断言把"像不像那段音乐"翻译成频谱与包络上的可观测量。

// bandRMS 用 Butterworth 带通壳拎出频段，返回整段里最响那一窗的均方根。
//
// 这里刻意不用 Goertzel：相干测量会把噪声成分摊薄几十倍，而踩镲、气声、擦弦这些
// "高频"恰恰是噪声。滤波后求能量，乐音与噪声才在同一尺度上可比。
// 取"最响的一窗"而不是全段，指标因此与音轨长度无关，断言不必跟着编排改时长一起重写。
func bandRMS(x []float32, ch int, lo, hi float64) float64 {
	if hi >= Rate*0.45 {
		hi = Rate * 0.45
	}
	lp := lowpass(hi, 0.707)
	hp := highpass(lo, 0.707)
	win := int(math.Max(0.04, 2.0/lo) * Rate)
	var sum, best float64
	count := 0
	for i := 0; i < len(x)/2; i++ {
		v := hp.step(lp.step(float64(x[2*i+ch])))
		sum += v * v
		if count++; count == win {
			if r := math.Sqrt(sum / float64(count)); r > best {
				best = r
			}
			sum, count = 0, 0
		}
	}
	if count > win/2 {
		if r := math.Sqrt(sum / float64(count)); r > best {
			best = r
		}
	}
	return best
}

var diagBands = [][2]float64{
	{25, 60}, {60, 120}, {120, 300}, {300, 800},
	{800, 2000}, {2000, 4500}, {4500, 9000}, {9000, 15000},
}

// shares 把若干频段的峰值电平摊成百分比：编曲密不密、总音量多大都不影响重心在哪。
func shares(x []float32, ch int, bands [][2]float64) []float64 {
	vals := make([]float64, len(bands))
	total := 0.0
	for i, bd := range bands {
		vals[i] = bandRMS(x, ch, bd[0], bd[1])
		total += vals[i]
	}
	if total <= 0 {
		return vals
	}
	for i := range vals {
		vals[i] *= 100 / total
	}
	return vals
}

// bandShare 返回单个频段在给定频段表里的占比。
func bandShare(x []float32, ch int, bands [][2]float64, lo, hi float64) float64 {
	var total, want float64
	for _, bd := range bands {
		v := bandRMS(x, ch, bd[0], bd[1])
		total += v
		if bd[0] == lo && bd[1] == hi {
			want = v
		}
	}
	if total <= 0 {
		return 0
	}
	return 100 * want / total
}

// envelopePeaks 数整段的起音次数：低频包络过阈值后回落再抬起算一次。
// 底鼓、军鼓、字头都靠它来数，比看波形图可靠。
func envelopePeaks(x []float32, cut, refractory float64) int {
	lp := lowpass(cut, 0.7)
	var env, peak float64
	var vals []float64
	for i := 0; i < len(x)/2; i++ {
		v := math.Abs(lp.step(float64(x[2*i])))
		env += (v - env) / (0.012 * Rate)
		vals = append(vals, env)
		if env > peak {
			peak = env
		}
	}
	if peak <= 0 {
		return 0
	}
	th := peak * 0.45
	count := 0
	last := -1 << 30
	for i, v := range vals {
		if v > th && float64(i-last) > refractory*Rate {
			count++
			last = i
		}
	}
	return count
}

func stats(t *testing.T, tr Track) (peak, rms float64) {
	t.Helper()
	var sum float64
	for _, v := range tr.Data {
		f := float64(v)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			t.Fatalf("%s: 样本不是有限数", tr.ID)
		}
		if a := math.Abs(f); a > peak {
			peak = a
		}
		sum += f * f
	}
	rms = math.Sqrt(sum / float64(len(tr.Data)))
	return
}

func TestTrackShape(t *testing.T) {
	for _, id := range []string{"rock", "guoyue", "voice", "bgm"} {
		if !Has(id) {
			t.Fatalf("%s 没有生成音轨", id)
		}
		tr, ok := For(id)
		if !ok {
			t.Fatalf("%s 渲染失败", id)
		}
		peak, rms := stats(t, tr)
		if len(tr.Data) != tr.Frames*2 {
			t.Errorf("%s: 数据长度 %d 与帧数 %d 不匹配", id, len(tr.Data), tr.Frames)
		}
		if peak < 0.85 || peak > 0.95 {
			t.Errorf("%s: 峰值 %.3f 没落在归一化区间", id, peak)
		}
		if rms < 0.05 {
			t.Errorf("%s: 有效值 %.4f 太低，多半是段空音", id, rms)
		}
		// For 会缓存，所以这里绕过缓存重跑一遍生成器，验的是算法本身可重放。
		again := builders[id]().out(peakTarget)
		if again[1000] != tr.Data[1000] || again[len(again)-1] != tr.Data[len(tr.Data)-1] {
			t.Errorf("%s: 二次渲染不一致，确定性没保住", id)
		}
		t.Logf("%-8s %5.2fs peak=%.3f rms=%.3f", id, tr.Seconds, peak, rms)
	}
}

func TestRockArrangement(t *testing.T) {
	tr, _ := For("rock")
	s := shares(tr.Data, 0, diagBands)
	bass, mid, high := s[1], s[3], s[5]+s[6]
	if bass < 20 {
		t.Errorf("60-120Hz 只占 %.1f%%：底鼓和贝斯没铺住", bass)
	}
	if mid < 8 {
		t.Errorf("300-800Hz 只占 %.1f%%：吉他主体太薄", mid)
	}
	if high < bass/4 {
		t.Errorf("2k 以上 %.1f%% 相对低频 %.1f%% 太暗：听不见踩镲与吉他上盘", high, bass)
	}
	if n := envelopePeaks(tr.Data, 150, 0.12); n < 10 || n > 40 {
		t.Errorf("起音 %d 次，不像 132BPM 四小节", n)
	}
	t.Logf("低频 %.1f%% · 中频 %.1f%% · 高频 %.1f%%", bass, mid, high)
}

func TestGuoyueKeepsBassOutOfTheWay(t *testing.T) {
	tr, _ := For("guoyue")
	s := shares(tr.Data, 0, diagBands)
	bass, top := s[1], s[3]+s[4]+s[5]
	if top < bass*2 {
		t.Errorf("300-4500Hz 合计 %.1f%% 盖不过 60-120Hz 的 %.1f%%：民乐这段太糊了", top, bass)
	}
	r, _ := For("rock")
	if bandShare(r.Data, 0, diagBands, 60, 120) <= bass {
		t.Errorf("摇滚低频 %.1f%% 反而不比民乐 %.1f%% 厚",
			bandShare(r.Data, 0, diagBands, 60, 120), bass)
	}
	t.Logf("民乐低频 %.1f%% vs 摇滚低频 %.1f%%", bass,
		bandShare(r.Data, 0, diagBands, 60, 120))
}

func TestVoiceIsSpeechLike(t *testing.T) {
	tr, _ := For("voice")
	s := shares(tr.Data, 0, diagBands)
	voice := s[2] + s[3] + s[4]
	hiss := s[6] + s[7]
	if voice < 50 {
		t.Errorf("120-2000Hz 只占 %.1f%%：这段不像人在说话", voice)
	}
	if hiss > voice/4 {
		t.Errorf("高频噪声 %.1f%% 相对人声 %.1f%% 过响：这不是说话，是沙沙响", hiss, voice)
	}
	// 十个字每秒已经算快嘴，低于每秒两个字就不是句子了。
	n := envelopePeaks(tr.Data, 900, 0.09)
	if n < 20 || n > 70 {
		t.Errorf("字头 %d 个，十秒里不像连贯的说书", n)
	}
	t.Logf("音节起音 %d 次 / %.1fs ≈ %.1f 字每秒", n, tr.Seconds, float64(n)/tr.Seconds)
}

func TestBgmLoopsOnBarGrid(t *testing.T) {
	tr, _ := For("bgm")
	frames := 4 * 4 * int(Rate*60/150)
	if tr.Frames != frames {
		t.Errorf("长度 %d 帧，不是四小节整 %d 帧，循环会越跑越偏", tr.Frames, frames)
	}
	s := shares(tr.Data, 0, diagBands)
	if s[0] > 12 {
		t.Errorf("25-60Hz 占 %.1f%%：游戏音域不该有这种隆隆声", s[0])
	}
	if s[1]+s[2] < 40 {
		t.Errorf("60-300Hz 只占 %.1f%%：方波贝斯没走起来", s[1]+s[2])
	}
	if n := envelopePeaks(tr.Data, 1200, 0.1); n < 20 {
		t.Errorf("起音 %d 次，十六分琶音没跑起来", n)
	}
	t.Logf("次低频 %.1f%% · 贝斯 %.1f%% · 旋律区 %.1f%%", s[0], s[1]+s[2], s[3]+s[4]+s[5])
}
