package model

// 由 tools/gen.mjs 从 Web 版 src/model/presets.ts 生成，别手改：
// 数值漂一个字节，跨版对拍与旧会话就会静默错位。

type PresetChannel struct {
	Name    string
	Freq    float64
	Gain    float64
	Pan     float64
	Phase   float64
	Wave    Wave
	On      bool
	LFO     float64
	Depth   float64
	Target  Target
	Attack  float64
	Decay   float64
	Sustain float64
	Release float64
}

// Patch 把预设摊成模型认得的补丁；省略的调制项在生成期就已填成默认值。
func (p PresetChannel) Patch() Patch {
	f := func(v float64) *float64 { return &v }
	b := func(v bool) *bool { return &v }
	s := func(v string) *string { return &v }
	w := func(v Wave) *Wave { return &v }
	t := func(v Target) *Target { return &v }
	return Patch{Name: s(p.Name), Freq: f(p.Freq), Gain: f(p.Gain), Pan: f(p.Pan),
		Phase: f(p.Phase), Wave: w(p.Wave), On: b(p.On), Mute: b(false),
		LFO: f(p.LFO), Depth: f(p.Depth), Target: t(p.Target),
		Attack: f(p.Attack), Decay: f(p.Decay), Sustain: f(p.Sustain), Release: f(p.Release)}
}

type Preset struct {
	ID       string
	Label    string
	Hint     string
	Channels []PresetChannel
}

// Presets 的顺序即下拉与 CLI 的序号。Label/Hint 是规范中文口径（会话与旧命令认它），
// 界面文案走 t("preset.<id>.label")，两边由 parity 测试钉住。
var Presets = []Preset{
	{ID: "a440", Label: "A440 校音", Hint: "标准音高，单声道正弦", Channels: []PresetChannel{
		{Name: "A4", Freq: 440, Gain: 0.7, Pan: 0, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "beat2", Label: "拍频 2 Hz", Hint: "440 + 442 Hz 叠加产生每秒 2 次的强弱起伏", Channels: []PresetChannel{
		{Name: "440", Freq: 440, Gain: 0.6, Pan: 0, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "442", Freq: 442, Gain: 0.6, Pan: 0, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "binaural", Label: "双耳节拍 6 Hz", Hint: "需戴耳机：左耳 200 Hz、右耳 206 Hz", Channels: []PresetChannel{
		{Name: "L 200", Freq: 200, Gain: 0.75, Pan: -1, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "R 206", Freq: 206, Gain: 0.75, Pan: 1, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "triad", Label: "C 大三和弦", Hint: "C4-E4-G4 正弦叠加", Channels: []PresetChannel{
		{Name: "C4", Freq: 261.63, Gain: 0.65, Pan: -0.3, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "E4", Freq: 329.63, Gain: 0.55, Pan: 0, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "G4", Freq: 392, Gain: 0.55, Pan: 0.3, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "harmonic", Label: "谐波叠加（音色）", Hint: "基频 110 Hz + 2/3/4 次谐波，感受波形与泛音", Channels: []PresetChannel{
		{Name: "f", Freq: 110, Gain: 0.8, Pan: 0, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "2f", Freq: 220, Gain: 0.4, Pan: -0.2, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "3f", Freq: 330, Gain: 0.25, Pan: 0.2, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "4f", Freq: 440, Gain: 0.12, Pan: 0, Phase: 0, Wave: "triangle", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "sweep", Label: "扫频对比", Hint: "两个可滑动的锯齿/正弦，拖动频率看频谱移动", Channels: []PresetChannel{
		{Name: "Saw", Freq: 220, Gain: 0.35, Pan: -0.5, Phase: 0, Wave: "sawtooth", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Sine", Freq: 880, Gain: 0.5, Pan: 0.5, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "phase", Label: "相位差抵消", Hint: "两路同频反相：把声像都归零就互相抵消，拖相位看强弱", Channels: []PresetChannel{
		{Name: "440 A", Freq: 440, Gain: 0.6, Pan: -0.6, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "440 B", Freq: 440, Gain: 0.6, Pan: 0.6, Phase: 180, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "探针", Freq: 440, Gain: 0.3, Pan: 0, Phase: 90, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "minor", Label: "C 小三和弦", Hint: "C4-Eb4-G4 正弦叠加，比大三和弦暗", Channels: []PresetChannel{
		{Name: "C4", Freq: 261.63, Gain: 0.65, Pan: -0.4, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Eb4", Freq: 311.13, Gain: 0.55, Pan: 0, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "G4", Freq: 392, Gain: 0.55, Pan: 0.4, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "sus4", Label: "C 挂留四和弦", Hint: "C4-F4-G4：三音换成纯四度，悬着不解决", Channels: []PresetChannel{
		{Name: "C4", Freq: 261.63, Gain: 0.65, Pan: -0.4, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "F4", Freq: 349.23, Gain: 0.55, Pan: 0, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "G4", Freq: 392, Gain: 0.55, Pan: 0.4, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "dim", Label: "C 减三和弦", Hint: "C4-Eb4-Gb4：两个小三度相叠，听着发紧", Channels: []PresetChannel{
		{Name: "C4", Freq: 261.63, Gain: 0.65, Pan: -0.4, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Eb4", Freq: 311.13, Gain: 0.55, Pan: 0, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Gb4", Freq: 369.99, Gain: 0.55, Pan: 0.4, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "aug", Label: "C 增三和弦", Hint: "C4-E4-G#4：两个大三度相叠，明亮而漂浮", Channels: []PresetChannel{
		{Name: "C4", Freq: 261.63, Gain: 0.65, Pan: -0.4, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "E4", Freq: 329.63, Gain: 0.55, Pan: 0, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "G#4", Freq: 415.3, Gain: 0.55, Pan: 0.4, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "maj7", Label: "C 大七和弦", Hint: "C4-E4-G4-B4：大三和弦加 B4，柔和发腻", Channels: []PresetChannel{
		{Name: "C4", Freq: 261.63, Gain: 0.55, Pan: -0.45, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "E4", Freq: 329.63, Gain: 0.5, Pan: -0.15, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "G4", Freq: 392, Gain: 0.5, Pan: 0.15, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "B4", Freq: 493.88, Gain: 0.45, Pan: 0.45, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "dom7", Label: "C7 属七和弦", Hint: "C4-E4-G4-Bb4：大三和弦加小七度，听着要解决", Channels: []PresetChannel{
		{Name: "C4", Freq: 261.63, Gain: 0.55, Pan: -0.45, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "E4", Freq: 329.63, Gain: 0.5, Pan: -0.15, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "G4", Freq: 392, Gain: 0.5, Pan: 0.15, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Bb4", Freq: 466.16, Gain: 0.45, Pan: 0.45, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "min7", Label: "C 小七和弦", Hint: "C4-Eb4-G4-Bb4：小三和弦加小七度，爵士底色", Channels: []PresetChannel{
		{Name: "C4", Freq: 261.63, Gain: 0.55, Pan: -0.45, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Eb4", Freq: 311.13, Gain: 0.5, Pan: -0.15, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "G4", Freq: 392, Gain: 0.5, Pan: 0.15, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Bb4", Freq: 466.16, Gain: 0.45, Pan: 0.45, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "fifth", Label: "强力和弦 C-G", Hint: "C3-G3 纯五度、没有三音：失真吉他的标配", Channels: []PresetChannel{
		{Name: "C3", Freq: 130.81, Gain: 0.6, Pan: -0.5, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "G3", Freq: 196, Gain: 0.6, Pan: 0.5, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "rock", Label: "摇滚：贝斯与吉他", Hint: "E1 锯齿贝斯压底，E3/G3/B3 切音加 E5 高频主音：棕噪当底鼓、白噪当踩镲", Channels: []PresetChannel{
		{Name: "Bass E1", Freq: 41.2, Gain: 0.42, Pan: -0.1, Phase: 0, Wave: "sawtooth", On: true, LFO: 2, Depth: 0.4, Target: "amp", Attack: 0.01, Decay: 0.1, Sustain: 0.85, Release: 0.12},
		{Name: "Bass E2", Freq: 82.41, Gain: 0.26, Pan: -0.1, Phase: 0, Wave: "sine", On: true, LFO: 2, Depth: 0.35, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Kick", Freq: 60, Gain: 0.3, Pan: 0, Phase: 0, Wave: "brown", On: true, LFO: 1, Depth: 0.95, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Gtr E3", Freq: 164.81, Gain: 0.3, Pan: -0.45, Phase: 0, Wave: "sawtooth", On: true, LFO: 2, Depth: 0.55, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Gtr G3", Freq: 196, Gain: 0.26, Pan: -0.15, Phase: 0, Wave: "sawtooth", On: true, LFO: 2, Depth: 0.5, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Gtr B3", Freq: 246.94, Gain: 0.26, Pan: 0.15, Phase: 0, Wave: "sawtooth", On: true, LFO: 2, Depth: 0.5, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Lead E5", Freq: 659.26, Gain: 0.2, Pan: 0.4, Phase: 0, Wave: "sawtooth", On: true, LFO: 5.5, Depth: 0.3, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Hat", Freq: 8000, Gain: 0.14, Pan: 0.28, Phase: 0, Wave: "white", On: true, LFO: 4, Depth: 0.95, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Crash", Freq: 4000, Gain: 0.16, Pan: 0, Phase: 0, Wave: "pink", On: true, LFO: 0.5, Depth: 0.9, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "guoyue", Label: "中国民乐：五声高把位", Hint: "筝琶笛全在 880 Hz 以上，五声取 C-D-E-G-A：全表只有堂鼓一路下潜", Channels: []PresetChannel{
		{Name: "Gu C3", Freq: 130.81, Gain: 0.16, Pan: 0, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0.004, Decay: 0.4, Sustain: 0, Release: 0.5},
		{Name: "Pipa A5", Freq: 880, Gain: 0.26, Pan: -0.28, Phase: 0, Wave: "triangle", On: true, LFO: 9, Depth: 0.85, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Zheng C6", Freq: 1046.5, Gain: 0.34, Pan: -0.4, Phase: 0, Wave: "triangle", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0.005, Decay: 0.6, Sustain: 0.06, Release: 0.7},
		{Name: "Luo D6", Freq: 1174.66, Gain: 0.12, Pan: 0.22, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0.002, Decay: 1.6, Sustain: 0, Release: 1.8},
		{Name: "Zheng E6", Freq: 1318.51, Gain: 0.28, Pan: -0.14, Phase: 0, Wave: "triangle", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0.005, Decay: 0.8, Sustain: 0.04, Release: 0.8},
		{Name: "Zheng G6", Freq: 1567.98, Gain: 0.24, Pan: 0.14, Phase: 0, Wave: "triangle", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0.005, Decay: 0.7, Sustain: 0.05, Release: 0.7},
		{Name: "Dizi C7", Freq: 2093, Gain: 0.26, Pan: 0.4, Phase: 0, Wave: "sine", On: true, LFO: 6, Depth: 0.3, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Ban", Freq: 2600, Gain: 0.07, Pan: 0.25, Phase: 0, Wave: "white", On: true, LFO: 0.5, Depth: 0.9, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "voice", Label: "人声：评书共振峰", Hint: "110 Hz 基音配 700/1220/2600 Hz 共振峰，加齿音与换气：是音色近似，不是真语音", Channels: []PresetChannel{
		{Name: "F0 110", Freq: 110, Gain: 0.4, Pan: 0, Phase: 0, Wave: "sine", On: true, LFO: 4.6, Depth: 0.22, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "H2 220", Freq: 220, Gain: 0.14, Pan: 0, Phase: 0, Wave: "sine", On: true, LFO: 4.6, Depth: 0.2, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "F1 700", Freq: 700, Gain: 0.26, Pan: -0.06, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "F2 1220", Freq: 1220, Gain: 0.18, Pan: 0.06, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "F3 2600", Freq: 2600, Gain: 0.1, Pan: 0.1, Phase: 0, Wave: "sine", On: true, LFO: 0, Depth: 0, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Breath", Freq: 300, Gain: 0.05, Pan: -0.15, Phase: 0, Wave: "pink", On: true, LFO: 0.25, Depth: 0.9, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Sibilant", Freq: 5000, Gain: 0.05, Pan: 0.2, Phase: 0, Wave: "white", On: true, LFO: 1.6, Depth: 0.95, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
	}},

	{ID: "bgm", Label: "游戏 BGM：4 秒循环", Hint: "六路 LFO 速率全取 4 秒的整数分频，起一次就无缝接上，适合垫在关卡底下", Channels: []PresetChannel{
		{Name: "Bass C2", Freq: 65.41, Gain: 0.3, Pan: 0, Phase: 0, Wave: "sawtooth", On: true, LFO: 1, Depth: 0.7, Target: "amp", Attack: 0.01, Decay: 0.1, Sustain: 0.9, Release: 0.1},
		{Name: "Pad C3", Freq: 130.81, Gain: 0.22, Pan: -0.3, Phase: 0, Wave: "sine", On: true, LFO: 0.25, Depth: 0.35, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Pad G3", Freq: 196, Gain: 0.2, Pan: 0.3, Phase: 0, Wave: "triangle", On: true, LFO: 0.5, Depth: 0.3, Target: "amp", Attack: 0, Decay: 0, Sustain: 1, Release: 0},
		{Name: "Arp C5", Freq: 523.25, Gain: 0.18, Pan: -0.35, Phase: 0, Wave: "square", On: true, LFO: 4, Depth: 0.9, Target: "amp", Attack: 0.005, Decay: 0.12, Sustain: 0.6, Release: 0.1},
		{Name: "Arp E5", Freq: 659.26, Gain: 0.16, Pan: 0.35, Phase: 0, Wave: "triangle", On: true, LFO: 2, Depth: 0.85, Target: "amp", Attack: 0.005, Decay: 0.15, Sustain: 0.6, Release: 0.1},
		{Name: "Bell C6", Freq: 1046.5, Gain: 0.12, Pan: 0, Phase: 0, Wave: "sine", On: true, LFO: 0.5, Depth: 0.95, Target: "amp", Attack: 0.002, Decay: 0.9, Sustain: 0.2, Release: 1},
	}},

	{ID: "silence", Label: "清空", Hint: "全部停止并删除通道", Channels: []PresetChannel{}},
}

func FindPreset(id string) *Preset {
	for i := range Presets {
		if Presets[i].ID == id {
			return &Presets[i]
		}
	}
	return nil
}
