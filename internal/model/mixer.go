package model

import (
	"crypto/rand"
	"encoding/hex"
	"strconv"
)

// MediaState 是一路外部音频的混音参数。
type MediaState struct {
	Gain float64
	Pan  float64
	Mute bool
}

func blankMedia() MediaState { return MediaState{Gain: 0.8, Pan: 0, Mute: false} }

// EnvState 是会话里的环境档：按 key 存，避免下标随表顺序变化而漂移。
type EnvState struct {
	Key    string  `json:"key"`
	Amount float64 `json:"amount"`
}

// Patch 是"只改给出的那些字段"的补丁：指针为 nil 表示不动，与 TS 的 optional 同义。
type Patch struct {
	Name    *string
	Freq    *float64
	Gain    *float64
	Pan     *float64
	Phase   *float64
	Wave    *Wave
	On      *bool
	Mute    *bool
	Glide   *bool
	LFO     *float64
	Depth   *float64
	Target  *Target
	Attack  *float64
	Decay   *float64
	Sustain *float64
	Release *float64
}

// subscription 带上序号，退订才认得自己是哪一个。
type subscription struct {
	id int
	fn func()
}

// Mixer 是混音器的全部状态与规则：不碰 UI、不碰音频设备。
// 状态变化只通过 Subscribe 广播一个"变脏"事件，由视图重绘、由引擎刷新快照，
// 所以同一份状态能脱离窗口单测，也能随时被会话恢复。
type Mixer struct {
	channels  []*Channel
	listeners []subscription
	subSeq    int
	seq       int

	Master    float64
	SoloID    string
	Media     [MediaSlotCount]MediaState
	loaded    [MediaSlotCount]bool
	EnvIndex  int
	EnvAmount float64
}

func New() *Mixer {
	m := &Mixer{Master: 0.45, EnvAmount: 0.7}
	for i := range m.Media {
		m.Media[i] = blankMedia()
	}
	return m
}

// Subscribe 注册"变脏"回调，返回退订函数。
// Go 里函数值不能比较，所以退订按订阅序号做，而不是拿 fn 找回调。
func (m *Mixer) Subscribe(fn func()) func() {
	m.subSeq++
	id := m.subSeq
	m.listeners = append(m.listeners, subscription{id: id, fn: fn})
	var once bool
	return func() {
		if once {
			return
		}
		once = true
		for i, s := range m.listeners {
			if s.id == id {
				m.listeners = append(m.listeners[:i], m.listeners[i+1:]...)
				break
			}
		}
	}
}

func (m *Mixer) emit() {
	for _, s := range m.listeners {
		s.fn()
	}
}

func (m *Mixer) Channels() []*Channel { return m.channels }
func (m *Mixer) Size() int            { return len(m.channels) }

func (m *Mixer) Get(id string) *Channel {
	for _, c := range m.channels {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func (m *Mixer) ActiveCount() int {
	n := 0
	for _, c := range m.channels {
		if c.Audible(m.SoloID) {
			n++
		}
	}
	return n
}

func (m *Mixer) IsAudible(c *Channel) bool { return c.Audible(m.SoloID) }

// idSuffix 给通道 id 添一段随机尾巴，保证跨进程不撞车；取不到随机源时退回序号的确定值。
func idSuffix(seq int) string {
	var b [3]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.Itoa(seq%100000 + seq)
	}
	return hex.EncodeToString(b[:])[:5]
}

// ErrChannelLimit 报告通道数已满。
var errChannelLimit = modelError("channel limit reached")

type modelError string

func (e modelError) Error() string { return string(e) }

// Add 按补丁建一路通道，缺什么都取默认值。满 12 路返回错误。
func (m *Mixer) Add(p Patch) (*Channel, error) {
	if len(m.channels) >= MaxChannels {
		return nil, errChannelLimit
	}
	f := func(v *float64, def float64) float64 {
		if v == nil {
			return def
		}
		return *v
	}
	b := func(v *bool, def bool) bool {
		if v == nil {
			return def
		}
		return *v
	}
	name := "Sine " + strconv.Itoa(m.seq+1)
	if p.Name != nil {
		name = *p.Name
	}
	wave := WaveSine
	if p.Wave != nil {
		wave = SafeWave(string(*p.Wave))
	}
	target := TargetAmp
	if p.Target != nil {
		target = SafeTarget(string(*p.Target))
	}
	m.seq++
	c := &Channel{
		ID:      "ch" + strconv.Itoa(m.seq) + "-" + idSuffix(m.seq),
		Name:    name,
		Freq:    Clamp(f(p.Freq, 440), FreqMin, FreqMax),
		Gain:    Clamp(f(p.Gain, 0.6), 0, 1),
		Pan:     Clamp(f(p.Pan, 0), -1, 1),
		Phase:   NormPhase(f(p.Phase, 0)),
		Wave:    wave,
		On:      b(p.On, false),
		Mute:    b(p.Mute, false),
		Glide:   b(p.Glide, false),
		LFO:     Clamp(f(p.LFO, 0), 0, LFORateMax),
		Depth:   Clamp(f(p.Depth, 0), 0, 1),
		Target:  target,
		Attack:  Clamp(f(p.Attack, 0), 0, EnvStageMax),
		Decay:   Clamp(f(p.Decay, 0), 0, EnvStageMax),
		Sustain: Clamp(f(p.Sustain, 1), 0, 1),
		Release: Clamp(f(p.Release, 0), 0, EnvStageMax),
	}
	m.channels = append(m.channels, c)
	m.emit()
	return c, nil
}

func (m *Mixer) Remove(id string) {
	for i, c := range m.channels {
		if c.ID != id {
			continue
		}
		m.channels = append(m.channels[:i], m.channels[i+1:]...)
		if m.SoloID == id {
			m.SoloID = ""
		}
		m.emit()
		return
	}
}

// Update 只改补丁里给出的字段，每一项都过一遍约束。
func (m *Mixer) Update(id string, p Patch) {
	c := m.Get(id)
	if c == nil {
		return
	}
	set := func(dst *float64, v *float64, lo, hi float64) {
		if v != nil {
			*dst = Clamp(*v, lo, hi)
		}
	}
	set(&c.Freq, p.Freq, FreqMin, FreqMax)
	set(&c.Gain, p.Gain, 0, 1)
	set(&c.Pan, p.Pan, -1, 1)
	if p.Phase != nil {
		c.Phase = NormPhase(*p.Phase)
	}
	if p.Wave != nil {
		c.Wave = SafeWave(string(*p.Wave))
	}
	if p.Name != nil {
		c.Name = *p.Name
	}
	if p.Glide != nil {
		c.Glide = *p.Glide
	}
	if p.Mute != nil {
		c.Mute = *p.Mute
	}
	if p.On != nil {
		c.On = *p.On
	}
	set(&c.LFO, p.LFO, 0, LFORateMax)
	set(&c.Depth, p.Depth, 0, 1)
	if p.Target != nil {
		c.Target = SafeTarget(string(*p.Target))
	}
	set(&c.Attack, p.Attack, 0, EnvStageMax)
	set(&c.Decay, p.Decay, 0, EnvStageMax)
	set(&c.Sustain, p.Sustain, 0, 1)
	set(&c.Release, p.Release, 0, EnvStageMax)
	m.emit()
}

func (m *Mixer) SetMaster(v float64) {
	m.Master = Clamp(v, 0, 1)
	m.emit()
}

// SetSolo 传空串取消独奏；传已独奏的 id 则取消。
func (m *Mixer) SetSolo(id string) {
	if m.SoloID == id {
		id = ""
	}
	m.SoloID = id
	m.emit()
}

func (m *Mixer) MediaAt(slot int) *MediaState { return &m.Media[MediaSlot(slot)] }

func (m *Mixer) UpdateMedia(slot int, gain, pan *float64, mute *bool) {
	md := m.MediaAt(slot)
	if gain != nil {
		md.Gain = Clamp(*gain, 0, 1)
	}
	if pan != nil {
		md.Pan = Clamp(*pan, -1, 1)
	}
	if mute != nil {
		md.Mute = *mute
	}
	m.emit()
}

// SetMediaLoaded 报告某一路是否真的接了文件：装载失败或换文件时由控制器报进来。
func (m *Mixer) SetMediaLoaded(slot int, loaded bool) {
	i := MediaSlot(slot)
	if m.loaded[i] == loaded {
		return
	}
	m.loaded[i] = loaded
	if !loaded && m.SoloID == MediaID(i) {
		m.SoloID = ""
	}
	m.emit()
}

func (m *Mixer) HasMedia(slot int) bool { return m.loaded[MediaSlot(slot)] }

func (m *Mixer) LoadedMediaCount() int {
	n := 0
	for _, on := range m.loaded {
		if on {
			n++
		}
	}
	return n
}

// MediaAudible 与通道侧 IsAudible 同构：没接文件的一律不可听，
// 独奏切换才不会把总输出钉死在静音。
func (m *Mixer) MediaAudible(slot int) bool {
	i := MediaSlot(slot)
	return m.loaded[i] && !m.Media[i].Mute && (m.SoloID == "" || m.SoloID == MediaID(i))
}

func (m *Mixer) EnvSpec() EnvSpec { return EnvAt(m.EnvIndex) }

func (m *Mixer) SetEnvIndex(index int) {
	if index < 0 || index >= len(Environments) {
		index = 0
	}
	m.EnvIndex = index
	m.emit()
}

func (m *Mixer) SetEnvAmount(v float64) {
	m.EnvAmount = Clamp(v, 0, 1)
	m.emit()
}

func (m *Mixer) StartAll() { m.setAll(true) }
func (m *Mixer) StopAll()  { m.setAll(false) }

func (m *Mixer) setAll(on bool) {
	changed := false
	for _, c := range m.channels {
		if c.On == on {
			continue
		}
		c.On = on
		changed = true
	}
	if changed {
		m.emit()
	}
}

func (m *Mixer) Clear() {
	if len(m.channels) == 0 && m.SoloID == "" {
		return
	}
	m.channels = nil
	m.SoloID = ""
	m.emit()
}

// ApplyPreset 未知 id 什么都不做，与另两版同口径。
func (m *Mixer) ApplyPreset(id string) bool {
	p := FindPreset(id)
	if p == nil {
		return false
	}
	m.channels = nil
	m.SoloID = ""
	for i := range p.Channels {
		m.Add(p.Channels[i].Patch())
	}
	m.emit()
	return true
}

// Snapshot 是音频侧只读的一份拷贝：引擎每块取一次，于是 UI 线程与音频线程不共享可写字段。
type Snapshot struct {
	Master    float64
	SoloID    string
	Channels  []Channel
	Media     [MediaSlotCount]MediaState
	Loaded    [MediaSlotCount]bool
	Env       EnvSpec
	EnvAmount float64
}

func (m *Mixer) Snapshot() Snapshot {
	s := Snapshot{Master: m.Master, SoloID: m.SoloID, Env: m.EnvSpec(), EnvAmount: m.EnvAmount}
	s.Channels = make([]Channel, 0, len(m.channels))
	for _, c := range m.channels {
		s.Channels = append(s.Channels, c.Clone())
	}
	s.Media = m.Media
	s.Loaded = m.loaded
	return s
}

// audibleCountOf 给快照用（引擎里判断独奏是否命中通道）。
func (s *Snapshot) Audible(c *Channel) bool { return c.Audible(s.SoloID) }
