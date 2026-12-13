package engine

import (
	"math"
	"testing"

	"github.com/qoder/freqmixer/internal/model"
)

// bedEngine 挂一段一秒的 1kHz 正弦当生成音轨，通道一律不出声：
// 读出来的信号只可能来自那一槽，验的就是 attach 这条路本身。
func bedEngine(t *testing.T) *Engine {
	t.Helper()
	m := model.New()
	if !m.ApplyPreset("silence") {
		t.Fatalf("没有预设 silence")
	}
	m.SetEnvIndex(0)
	if m.EnvSpec().Key != "bypass" {
		t.Fatalf("0 档不是直出，循环对拍会被混响糊掉")
	}
	m.SetMediaLoaded(0, true)
	gain, pan, mute := 1.0, 0.0, false
	m.UpdateMedia(0, &gain, &pan, &mute)

	e := New()
	e.SetSnapshot(m.Snapshot())
	// 48 个样本一周 = 1kHz 整，一秒正好 48 周，所以它自己就是个环。
	const frames = 48000
	samples := make([]float32, frames*2)
	for i := 0; i < frames; i++ {
		v := float32(0.3 * math.Sin(2*math.Pi*float64(i)/48))
		samples[2*i], samples[2*i+1] = v, v
	}
	if err := e.AttachSamples(0, "rock", 48000, 2, samples); err != nil {
		t.Fatalf("AttachSamples: %v", err)
	}
	return e
}

func TestAttachSamplesPlaysAndLoops(t *testing.T) {
	e := bedEngine(t)
	if got := e.GeneratedID(0); got != "rock" {
		t.Errorf("GeneratedID = %q, 期望 rock", got)
	}
	if got := e.MediaPath(0); got != "music:rock" {
		t.Errorf("MediaPath = %q, 期望带 music: 前缀", got)
	}
	if id := e.GeneratedID(1); id != "" {
		t.Errorf("空槽 1 报出了 %q", id)
	}

	buf := readAll(t, e, int(Rate)*3/2)
	finite(t, "bed", buf)

	var sum float64
	for i := 0; i < len(buf)/2; i++ {
		if i < int(Rate)/4 {
			continue // 头一段留给起播
		}
		sum += float64(buf[2*i]) * float64(buf[2*i])
	}
	if rms := math.Sqrt(sum / float64(len(buf)/2-Rate/4)); rms < 0.05 {
		t.Errorf("有效值 %.4f 太低：生成音轨根本没混进输出", rms)
	}

	// 源本身就是整秒循环体，采样率又与引擎一致，所以隔整整一秒必须对得上。
	// 对不上说明 sliceSource 的 SetPosition 没真回到开头，或者绕回时掉了帧。
	var worst float64
	for i := int(Rate) / 2; i < int(Rate); i++ {
		if d := math.Abs(float64(buf[2*i]) - float64(buf[2*(i+int(Rate)/2)])); d > worst {
			worst = d
		}
	}
	if worst > 1e-3 {
		t.Errorf("循环点最大偏差 %.5f：绕回没有接上", worst)
	}
}

func TestAttachSamplesReplacesFile(t *testing.T) {
	m := model.New()
	m.ApplyPreset("silence")
	e := New()
	e.SetSnapshot(m.Snapshot())

	// 同一槽先挂生成音轨再挂另一段：旧的必须被挤掉，且不能漏下第二个"生成"标记。
	if err := e.AttachSamples(2, "bgm", int(Rate), 2, make([]float32, Rate*2)); err != nil {
		t.Fatalf("第一次挂载: %v", err)
	}
	if err := e.AttachSamples(2, "voice", int(Rate), 2, make([]float32, Rate*2)); err != nil {
		t.Fatalf("第二次挂载: %v", err)
	}
	if got := e.GeneratedID(2); got != "voice" {
		t.Errorf("GeneratedID = %q, 期望换成 voice", got)
	}
	if e.MediaPath(0) != "" || e.MediaPath(1) != "" || e.MediaPath(3) != "" {
		t.Errorf("换槽串到了别的槽位: %q %q %q", e.MediaPath(0), e.MediaPath(1), e.MediaPath(3))
	}
}

func TestSliceSourceReadsWholeFrames(t *testing.T) {
	samples := make([]float32, 10)
	for i := range samples {
		samples[i] = float32(i)
	}
	s := &sliceSource{rate: 48000, chans: 2, frames: 5, samples: samples}
	if s.Len() != 5 || s.SampleRate() != 48000 || s.Channels() != 2 {
		t.Fatalf("元信息不对: len=%d rate=%d ch=%d", s.Len(), s.SampleRate(), s.Channels())
	}
	// 装不下整帧的空间要用起来：宁可只写 2 个样本，也绝不切出半个立体声帧。
	if n, err := s.Read(make([]float32, 3)); n != 2 || err != nil {
		t.Errorf("半帧缓冲: n=%d err=%v", n, err)
	}
	buf := make([]float32, 6)
	if n, err := s.Read(buf); n != 6 || err != nil {
		t.Fatalf("读满: n=%d err=%v", n, err)
	}
	for i, v := range buf {
		if v != float32(i+2) {
			t.Fatalf("样本错位: buf[%d]=%v, 期望 %d", i, v, i+2)
		}
	}
	if n, err := s.Read(buf); n != 2 || err != nil {
		t.Errorf("尾帧: n=%d err=%v", n, err)
	}
	if _, err := s.Read(buf); err == nil {
		t.Errorf("读过头了却没报 EOF")
	}
	if err := s.SetPosition(2); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.Read(buf); n != 6 || buf[0] != 4 {
		t.Errorf("SetPosition 之后: n=%d buf[0]=%v", n, buf[0])
	}
	if err := s.SetPosition(-1); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.Read(buf); n != 6 || buf[0] != 0 {
		t.Errorf("负位置没有夹到开头: n=%d buf[0]=%v", n, buf[0])
	}
}
