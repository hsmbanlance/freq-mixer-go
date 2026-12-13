// Command audioprobe 只回答一个问题：这台机器上 MyGo 的出声通路开不开得起来。
//
// 它不开窗口、不读会话、不碰任何用户状态——塞一个 440 Hz 正弦给 audio.Player，
// 播一秒半，然后把 audio.Err() 原样打出来。跨平台验收时比"启动 GUI 再想办法点播放"
// 便宜得多，也不抢屏幕焦点。
package main

import (
	"fmt"
	"io"
	"math"
	"os"
	"time"

	"github.com/egoist/mygo/audio"
)

type tone struct{ phase float64 }

func (t *tone) SampleRate() int         { return 48000 }
func (t *tone) Channels() int           { return 2 }
func (t *tone) Len() int64              { return -1 }
func (t *tone) SetPosition(int64) error { return nil }

func (t *tone) Read(buf []float32) (int, error) {
	if len(buf) < 2 {
		return 0, io.ErrShortBuffer
	}
	step := 2 * math.Pi * 440 / 48000
	for i := 0; i+1 < len(buf); i += 2 {
		v := float32(0.25 * math.Sin(t.phase))
		buf[i], buf[i+1] = v, v
		t.phase += step
		if t.phase > 2*math.Pi {
			t.phase -= 2 * math.Pi
		}
	}
	return len(buf) &^ 1, nil
}

func main() {
	audio.SetLatency(audio.LatencyInteractive)
	p := audio.NewPlayer(&tone{})
	p.Play()
	time.Sleep(1500 * time.Millisecond)

	playing := p.Playing()
	err := audio.Err()
	p.Stop()

	fmt.Printf("backend probe: playing=%v err=%v\n", playing, err)
	if err != nil {
		os.Exit(1)
	}
}
