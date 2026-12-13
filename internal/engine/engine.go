package engine

import (
	"math"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/qoder/freqmixer/internal/model"
)

// 实时输出固定 48 kHz 立体声——这是 MyGo audio 包的口径，不是这里选的。
const (
	Rate     = 48000.0
	Channels = 2
	// BlockFrames 是状态刷新的粒度：一次 Read 最多按这么多帧重取快照。
	// 2048 帧 ≈ 43 ms，滑杆改动足够跟手，又不会把锁按帧抢。
	BlockFrames = 2048
)

// Engine 既是一路"永远读不完"的 audio.Decoder，也持有全部跨块状态。
//
// 线程模型：UI 线程只通过 SetSnapshot 推进来一份状态拷贝（12 路 ≈ 4 KB），
// 音频线程在 Read 里读它。通道的可写字段留在 UI 侧，两边不共享指针，
// 所以不会出现滑杆写到一半被音频线程读走的撕裂。
type Engine struct {
	mu    sync.Mutex
	snap  model.Snapshot
	media [model.MediaSlotCount]*mediaTrack

	// peak 是最近一块的样本峰值，音频线程写、UI 线程读，所以走原子而非那把锁。
	peak atomic.Uint64
	// focusScale 同理，只是默认值是 1 而不是 0：存的是 float64 的位。
	// 安卓被别人抢焦点时压到 25%，桌面上永远是 1。
	focusScale atomic.Uint64

	// 以下只在音频线程用，不加锁。
	voices map[string]*voice
	fx     *envFX
	fxKey  string
	left   []float32
	right  []float32
	gain   []float32
	swing  []float32
}

func New() *Engine {
	e := &Engine{
		voices: map[string]*voice{},
		fx:     newEnvFX(),
		left:   make([]float32, BlockFrames),
		right:  make([]float32, BlockFrames),
		gain:   make([]float32, BlockFrames),
		swing:  make([]float32, BlockFrames),
	}
	e.focusScale.Store(math.Float64bits(1))
	return e
}

// SetFocusScale 贴音频焦点让路的比例（1 = 没让）。只影响实时通路：
// 离线渲染走 RenderToWAV，那是"导出文件"，不是"给别人让道"。
func (e *Engine) SetFocusScale(scale float64) { e.focusScale.Store(math.Float64bits(scale)) }

// FocusScale 报生效中的让路比例：没贴过或贴了个非正数都是 1——
// 归零是静音按钮的活，不该由系统抢占顺手做掉。
func (e *Engine) FocusScale() float64 {
	if v := math.Float64frombits(e.focusScale.Load()); v > 0 {
		return v
	}
	return 1
}

// SetSnapshot 由 Mixer 的"变脏"回调驱动。
func (e *Engine) SetSnapshot(s model.Snapshot) {
	e.mu.Lock()
	e.snap = s
	e.mu.Unlock()
}

func (e *Engine) Snapshot() model.Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.snap
}

// audio.Decoder 的元信息三件套。
func (e *Engine) SampleRate() int { return Rate }
func (e *Engine) Channels() int   { return Channels }

// Len 返回 -1：这是无限流，播放器不会因为"读完"而停。
func (e *Engine) Len() int64 { return -1 }

// SetPosition 对生成流没有绝对位置可言，只把状态清干净——重新起播时包络从头走。
func (e *Engine) SetPosition(frame int64) error {
	e.voices = map[string]*voice{}
	for _, t := range e.tracks() {
		if t != nil {
			t.seek(0)
		}
	}
	return nil
}

// Read 混出 buf 要求的帧数。buf 的长度由 audio 侧给，一定是整数帧。
func (e *Engine) Read(buf []float32) (int, error) {
	total := len(buf) / Channels
	written := 0
	for total > 0 {
		n := min(total, BlockFrames)
		e.block(buf[written:written+n*Channels], n)
		written += n * Channels
		total -= n
	}
	return written, nil
}

// block 处理一整块：dry 混音 → 外部音频 → 环境链 → 主输出软限幅。
func (e *Engine) block(out []float32, frames int) {
	s := e.Snapshot()
	tracks := e.tracks()

	left := e.left[:frames]
	right := e.right[:frames]
	for i := 0; i < frames; i++ {
		left[i] = 0
		right[i] = 0
	}

	mixInto(s.Channels, func(c *model.Channel) bool { return c.Audible(s.SoloID) },
		true, frames, Rate, e.voices, left, right, e.gain[:frames], e.swing[:frames])

	for slot, t := range tracks {
		if t == nil {
			continue
		}
		if !e.mediaAudible(s, slot) {
			continue
		}
		t.mix(left, right, frames, s.Media[slot])
	}

	// 环境档只在换档或改强度时重建表，逐帧只走滤波器。
	if key := envKey(s); key != e.fxKey {
		e.fx.Configure(s.Env, s.EnvAmount, Rate)
		e.fxKey = key
	}
	e.fx.Process(left, right, frames)

	// 让路比例乘在主输出上，位置与 Web 版的 bus.gain = master × focusScale 一致：
	// 先缩放再软限幅，所以让道时电平表跟着变轻——"我在给别人让道"因此是看得见的。
	peak := 0.0
	shapeOut(left, right, s.Master*e.FocusScale(), frames, out, &peak)
	e.peak.Store(math.Float64bits(peak))
}

// Peak 报告最近一块的峰值（0..1），界面拿它画电平表。
// 没有音频在拉流时它就是最后一次出声那块的余值，所以调用方自己按时间衰减。
func (e *Engine) Peak() float64 { return math.Float64frombits(e.peak.Load()) }

// mediaAudible 与模型层同口径：没接文件、静音、或独奏没命中的槽都不进链。
func (e *Engine) mediaAudible(s model.Snapshot, slot int) bool {
	return s.Loaded[slot] && !s.Media[slot].Mute &&
		(s.SoloID == "" || s.SoloID == model.MediaID(slot))
}

func envKey(s model.Snapshot) string {
	return s.Env.Key + "@" + strconv.FormatFloat(math.Round(s.EnvAmount*1e6), 'f', 0, 64)
}
