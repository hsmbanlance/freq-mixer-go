package engine

import (
	"errors"
	"io"
	"math"
	"os"
	"sync"

	"github.com/egoist/mygo/audio"
	"github.com/qoder/freqmixer/internal/model"
)

// 外部音频垫底通道：与另两版同一个"4 槽"口径。
//
// Web 用 MediaElementSource、Godot 用 AudioStreamPlayer，重采样都交给平台。
// MyGo 的 audio 包能把文件解成 float32，但没有把两路 PCM 相加的入口，
// 所以这里自己按块拉流 + 线性重采样，混进同一份 left/right 再走环境链——
// 外部音频因此和振荡器共享同一套滤波、混响与限幅，听起来在同一个空间里。

// mediaLag 是预读余量：跨块边界时下一帧已经躺在缓冲里，插值不用回看。
const mediaLag = 1024

// mediaTrack 是一路已装载的外部音频，全部字段由 mu 保护（音频线程与 UI 线程都会碰）。
type mediaTrack struct {
	mu    sync.Mutex
	path  string
	file  *os.File // 解码器边读边要它，装载期间不能关
	dec   audio.Decoder
	rate  float64
	chans int

	looped bool      // 本轮是否已经绕回过开头，防空文件打转
	base   int64     // buf 首帧在文件里的帧号
	have   int       // buf 里有效的帧数
	buf    []float32 // 原生采样率的交织立体声
	pos    float64   // 文件绝对帧位（原生率）
}

var errMediaFormat = errors.New("engine: 无法识别的音频格式")

// LoadMedia 打开文件并占住槽位。解码器建不起来就原样退回错误，界面据此提示。
func (e *Engine) LoadMedia(slot int, path string) error {
	i := model.MediaSlot(slot)
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	dec, _, err := audio.NewDecoder(f)
	if err != nil {
		f.Close()
		if errors.Is(err, audio.ErrFormat) {
			return errMediaFormat
		}
		return err
	}
	ch := dec.Channels()
	switch {
	case ch < 1:
		ch = 1
	case ch > 2:
		ch = 2
	}
	frames := BlockFrames + mediaLag + 4
	t := &mediaTrack{
		path:  path,
		file:  f,
		dec:   dec,
		rate:  math.Max(float64(dec.SampleRate()), 1),
		chans: ch,
		buf:   make([]float32, frames*2),
	}
	e.attach(i, t)
	return nil
}

// MediaPath 报告某槽当前挂的文件，界面用它显示"已装载"。
func (e *Engine) MediaPath(slot int) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if t := e.media[model.MediaSlot(slot)]; t != nil {
		return t.path
	}
	return ""
}

// UnloadMedia 释放槽位；调用方负责把 Mixer 的 loaded 标记同步成 false。
func (e *Engine) UnloadMedia(slot int) {
	i := model.MediaSlot(slot)
	e.mu.Lock()
	t := e.media[i]
	e.media[i] = nil
	e.mu.Unlock()
	if t != nil && t.file != nil {
		t.file.Close() // 释放句柄：Android 上被占用的文件是不让删的
	}
}

func (e *Engine) tracks() [model.MediaSlotCount]*mediaTrack {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.media
}

// seek 回到文件开头并丢掉缓冲；循环播放与 Reset 都走这里。
func (t *mediaTrack) seek(frame int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.dec == nil {
		return
	}
	if err := t.dec.SetPosition(frame); err != nil {
		return
	}
	t.base = frame
	t.pos = float64(frame)
	t.have = 0
}

// mix 把 frames 帧外部音频加进 left/right。
// 采样率不同时线性插值：44.1k→48k 这类常见组合误差在 1e-4 量级，
// 对垫底人声够用，且不像最近邻那样带出混叠毛刺。
//
// 声像沿用振荡器那条律（pan<0 时右路拿满、左路收 1+pan），逐通道乘：
// 立体声源因此保留宽度，只整体偏移，不会被折成单声道。
func (t *mediaTrack) mix(left, right []float32, frames int, md model.MediaState) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.dec == nil || frames <= 0 {
		return
	}
	g := md.Gain * 0.5
	gl := g * (1 - math.Max(0, md.Pan))
	gr := g * (1 + math.Min(0, md.Pan))
	speed := t.rate / Rate

	for i := 0; i < frames; i++ {
		var idx int
		var f float64
		for {
			idx = int(math.Floor(t.pos))
			f = t.pos - float64(idx)
			if idx >= int(t.base) && idx+1 < int(t.base)+t.have {
				break
			}
			if !t.ensure(idx) {
				return // 解码器读不动了：这一块剩余部分留静音
			}
		}
		i0 := (idx - int(t.base)) * 2
		i1 := i0 + 2
		l0, r0 := float64(t.buf[i0]), float64(t.buf[i0+1])
		l1, r1 := float64(t.buf[i1]), float64(t.buf[i1+1])
		left[i] += float32((l0 + (l1-l0)*f) * gl)
		right[i] += float32((r0 + (r1-r0)*f) * gr)
		t.pos += speed
	}
}

// ensure 保证 idx 与 idx+1 都在缓冲里：丢掉播完的帧、往后补读，读到结尾就绕回开头。
// 外部垫底是要跟着混音一直转的，所以循环点由这里自己处理，而不是把 EOF 抛给播放器。
func (t *mediaTrack) ensure(idx int) bool {
	cap := len(t.buf) / 2
	if drop := idx - int(t.base); drop > 0 {
		if drop > t.have {
			drop = t.have
		}
		copy(t.buf, t.buf[drop*2:t.have*2])
		t.base += int64(drop)
		t.have -= drop
	}
	if idx < int(t.base) {
		if err := t.dec.SetPosition(int64(idx)); err != nil {
			return false
		}
		t.base = int64(idx)
		t.have = 0
	}
	wrapped := false
	for int(t.base)+t.have <= idx+1 {
		free := cap - t.have
		if free <= 0 {
			return true
		}
		n, err := t.dec.Read(t.buf[t.have*2 : t.have*2+free*t.chans])
		if frames := n / t.chans; frames > 0 {
			t.looped = false
			if t.chans == 1 {
				t.expandMono(frames)
			}
			t.have += frames
			continue
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return false
		}
		if wrapped || t.looped {
			return false // 绕回后一帧都读不出来：文件是空的，别转圈
		}
		// 绕回不重置播放位，而是让帧号继续往前数：缓冲里已有的帧留在原地，
		// 新读进来的接在尾部。若把 base 与 pos 一起清零，最后一帧永远凑不齐
		// 插值要的"下一帧"，每一圈就少播一样本——对整段循环的生成音轨，
		// 这就是一秒一次的咔哒。
		next := int64(t.base) + int64(t.have)
		back := next
		if total := t.dec.Len(); total > 0 {
			back %= total
		} else {
			back = 0 // 长度未知（流式源）：只能从头再读一遍
		}
		if serr := t.dec.SetPosition(back); serr != nil {
			return false
		}
		wrapped = true
		t.looped = true
	}
	return true
}

// expandMono 就地把 free 个单声道样本展成交织立体声。
// 从后往前写：每个样本落到 2i 与 2i+1，永远写在还没读的低位之后。
func (t *mediaTrack) expandMono(frames int) {
	for i := frames - 1; i >= 0; i-- {
		v := t.buf[t.have*2+i]
		t.buf[(t.have+i)*2] = v
		t.buf[(t.have+i)*2+1] = v
	}
}
