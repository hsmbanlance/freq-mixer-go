// Package model 是频率混音器的模型层：状态、约束与全部纯函数。
//
// 它与 Web 版 src/model/*.ts、Godot 版 scripts/model/*.gd 是同一份语义的第三种写法，
// 数值口径逐条对齐（含滑杆映射、相位取模、噪声表与调制递推），
// 这样三份实现能共用会话文件，也能拿同一份对拍基线互相验证。
package model

import (
	"math"
	"strconv"
	"strings"
)

// Wave 是波形令牌。顺序即界面下拉与 CLI 的序号，与 Web 版 WAVES / Godot 版 WAVES 同序。
type Wave string

const (
	WaveSine     Wave = "sine"
	WaveSquare   Wave = "square"
	WaveSawtooth Wave = "sawtooth"
	WaveTriangle Wave = "triangle"
	WaveWhite    Wave = "white"
	WavePink     Wave = "pink"
	WaveBrown    Wave = "brown"
)

var Waves = []Wave{WaveSine, WaveSquare, WaveSawtooth, WaveTriangle, WaveWhite, WavePink, WaveBrown}

// WaveLabels 是会话与旧命令的规范中文口径；界面文案走 t("wave.<wave>")，两边由对拍断言钉住。
var WaveLabels = []string{"正弦", "方波", "锯齿", "三角", "白噪声", "粉噪声", "棕噪声"}

// Target 是 LFO 的摆动对象。
type Target string

const (
	TargetAmp   Target = "amp"
	TargetPhase Target = "phase"
)

var Targets = []Target{TargetAmp, TargetPhase}

const (
	FreqMin     = 20.0
	FreqMax     = 20000.0
	MaxChannels = 12
	PhaseMax    = 360.0
	LFORateMax  = 20.0
	// LFOPhaseDeg：深度 1 时相位摆在 ±180 度（半个周期），再多听感上就是另一个音高了。
	LFOPhaseDeg = 180.0
	EnvStageMax = 8.0
	// TableSize 是波形表长度；噪声表另有 NOISE_TABLE_SIZE。
	TableSize      = 2048
	TableCacheMax  = 96
	MediaSlotCount = 4
	MediaIDBase    = -700
)

// IsNoise 判断波形是不是色噪声：噪声是全频带的，频率/滑音/相位差都不参与。
func IsNoise(w Wave) bool {
	return w == WaveWhite || w == WavePink || w == WaveBrown
}

// SafeWave 把认不出的波形名退回 sine，与 Web 版 safeWave 同口径。
func SafeWave(v string) Wave {
	for _, w := range Waves {
		if string(w) == v {
			return w
		}
	}
	return WaveSine
}

// SafeTarget 把认不出的 LFO 目标退回 amp。
func SafeTarget(v string) Target {
	for _, t := range Targets {
		if string(t) == v {
			return t
		}
	}
	return TargetAmp
}

// Channel 是一路发声通道。字段直接暴露，视图层的滑杆改的就是它，
// 音频侧则每块读一份 Snapshot，所以两侧不会共享可写字段。
type Channel struct {
	ID      string
	Name    string
	Freq    float64
	Gain    float64
	Pan     float64
	Phase   float64
	Wave    Wave
	On      bool
	Mute    bool
	Glide   bool
	LFO     float64
	Depth   float64
	Target  Target
	Attack  float64
	Decay   float64
	Sustain float64
	Release float64
}

// Clone 深拷贝一路，供快照与预设套用使用。
func (c *Channel) Clone() Channel {
	d := *c
	return d
}

func Clamp(v, lo, hi float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return lo
	}
	return math.Min(hi, math.Max(lo, v))
}

// NormPhase 取模到 [0,360)：720→0、-90→270。
func NormPhase(deg float64) float64 {
	if math.IsNaN(deg) || math.IsInf(deg, 0) {
		return 0
	}
	v := math.Mod(deg, PhaseMax)
	if v < 0 {
		v += PhaseMax
	}
	return v
}

// PosToFreq / FreqToPos：滑杆位置 0..1000 与频率之间的对数映射，八度等距。
func PosToFreq(pos float64) float64 {
	t := Clamp(pos, 0, 1000) / 1000
	return FreqMin * math.Pow(FreqMax/FreqMin, t)
}

func FreqToPos(freq float64) float64 {
	ratio := Clamp(freq, FreqMin, FreqMax) / FreqMin
	return math.Log2(ratio) / math.Log2(FreqMax/FreqMin) * 1000
}

// Audible 是这一路该不该出声：闸门算在包络头上，静音/独奏/关电源都先走 release 尾巴。
func (c *Channel) Audible(soloID string) bool {
	return c.On && !c.Mute && (soloID == "" || soloID == c.ID)
}

// MediaSlot 把任意下标夹进合法槽位：脏下标不该让调用方崩掉。
func MediaSlot(slot int) int {
	if slot < 0 {
		return 0
	}
	if slot > MediaSlotCount-1 {
		return MediaSlotCount - 1
	}
	return slot
}

func MediaID(slot int) string {
	return "media" + strconv.Itoa(MediaSlot(slot))
}

// SlotOfMediaID 反查独奏 id 属于哪一路媒体；不是媒体 id 时返回 -1。
func SlotOfMediaID(id string) int {
	if !strings.HasPrefix(id, "media") {
		return -1
	}
	n, err := strconv.Atoi(id[len("media"):])
	if err != nil || n < 0 || n >= MediaSlotCount {
		return -1
	}
	return n
}
