package engine

import (
	"io"

	"github.com/qoder/freqmixer/internal/model"
)

// 生成音轨挂进媒体槽的入口。
//
// 内部合成的音乐不落盘：既没有解码器可开，也不该为了走同一条通路就先写成 WAV。
// 所以这里把内存里的 PCM 包成一个 audio.Decoder，剩下的拉流、重采样、循环、
// 增益与声像全部沿用 mediaTrack——垫底音乐和一首导入的歌在 DSP 上毫无区别。

// musicPathPrefix 标记"这一槽是生成的，不是文件"。界面据此显示本地化曲名，
// 而不是把某个不存在的路径当成文件名摆出来。
const musicPathPrefix = "music:"

// GeneratedID 从槽位路径里取出生成音轨的标识，非生成音轨返回空串。
func (e *Engine) GeneratedID(slot int) string {
	p := e.MediaPath(slot)
	if len(p) > len(musicPathPrefix) && p[:len(musicPathPrefix)] == musicPathPrefix {
		return p[len(musicPathPrefix):]
	}
	return ""
}

// sliceSource 是一段只读的交织 PCM。
// Len 报真实帧数（不是 -1），播放端的循环判定因此照常工作。
type sliceSource struct {
	rate    int
	chans   int
	frames  int64
	pos     int64
	samples []float32
}

func (s *sliceSource) SampleRate() int { return s.rate }
func (s *sliceSource) Channels() int   { return s.chans }
func (s *sliceSource) Len() int64      { return s.frames }

func (s *sliceSource) SetPosition(frame int64) error {
	s.pos = min(max(frame, 0), s.frames)
	return nil
}

// Read 写满整数个帧，宁可剩着也不截断半帧——上层按 chans 折算帧数，缺尾会错位。
func (s *sliceSource) Read(buf []float32) (int, error) {
	if s.pos >= s.frames {
		return 0, io.EOF
	}
	frames := len(buf) / s.chans
	if left := s.frames - s.pos; int64(frames) > left {
		frames = int(left)
	}
	if frames <= 0 {
		return 0, nil
	}
	from := s.pos * int64(s.chans)
	copy(buf, s.samples[from:from+int64(frames*s.chans)])
	s.pos += int64(frames)
	return frames * s.chans, nil
}

// AttachSamples 把一段现算的立体声 PCM 占住某个媒体槽，同槽原有的文件会被释放。
func (e *Engine) AttachSamples(slot int, id string, rate, chans int, samples []float32) error {
	if chans < 1 {
		chans = 1
	}
	if chans > 2 {
		chans = 2
	}
	if rate < 1 {
		rate = int(Rate)
	}
	frames := len(samples) / chans
	dec := &sliceSource{rate: rate, chans: chans, frames: int64(frames), samples: samples}
	i := model.MediaSlot(slot)
	e.attach(i, &mediaTrack{
		path:  musicPathPrefix + id,
		dec:   dec,
		rate:  float64(rate),
		chans: chans,
		buf:   make([]float32, (BlockFrames+mediaLag+4)*2),
	})
	return nil
}

// attach 换掉一槽并关掉被挤掉的文件句柄；句柄必须在解锁之后再关，
// 免得音频线程还攥着解码器。
func (e *Engine) attach(i int, t *mediaTrack) {
	e.mu.Lock()
	old := e.media[i]
	e.media[i] = t
	e.mu.Unlock()
	if old != nil && old.file != nil {
		old.file.Close()
	}
}
