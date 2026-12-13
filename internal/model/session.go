package model

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// 会话持久化：只做"模型状态 <-> JSON"，字段拼写与另两版一致，
// 这样 Web 导出的会话能直接被 Go 版读回来。
//
// 磁盘上用下划线键 lfo_depth / lfo_target（Godot 字典的拼写），但两种拼写都认，
// 早期 Web 会话不用重存。恢复的通道一律不发声：手机与浏览器都要求先有用户手势。

const SessionVersion = 3

// SessionFile 是用户目录下的会话文件名。
const SessionFile = "freq-mixer-session.json"

type SessionChannel struct {
	Name  *string  `json:"name,omitempty"`
	Freq  *float64 `json:"freq,omitempty"`
	Gain  *float64 `json:"gain,omitempty"`
	Pan   *float64 `json:"pan,omitempty"`
	Phase *float64 `json:"phase,omitempty"`
	Wave  *string  `json:"wave,omitempty"`
	Mute  *bool    `json:"mute,omitempty"`
	Glide *bool    `json:"glide,omitempty"`
	LFO   *float64 `json:"lfo,omitempty"`
	// 调制深度/目标有两种拼写：优先下划线，退回驼峰。
	LFODepthSnake *float64 `json:"lfo_depth,omitempty"`
	LFODepthCamel *float64 `json:"lfoDepth,omitempty"`
	LFOTgtSnake   *string  `json:"lfo_target,omitempty"`
	LFOTgtCamel   *string  `json:"lfoTarget,omitempty"`
	Attack        *float64 `json:"attack,omitempty"`
	Decay         *float64 `json:"decay,omitempty"`
	Sustain       *float64 `json:"sustain,omitempty"`
	Release       *float64 `json:"release,omitempty"`
}

type SavedState struct {
	V        *int             `json:"v,omitempty"`
	Master   *float64         `json:"master,omitempty"`
	Channels []SessionChannel `json:"channels"`
	Env      *EnvState        `json:"env,omitempty"`
}

// ToState 是会话用的纯数据视图：不保存 id 与 on。
func (m *Mixer) ToState() SavedState {
	v := SessionVersion
	chs := make([]SessionChannel, 0, len(m.channels))
	for _, c := range m.channels {
		name, freq, gain := c.Name, c.Freq, c.Gain
		pan, phase, mute, glide := c.Pan, c.Phase, c.Mute, c.Glide
		wave := string(c.Wave)
		lfo, depth := c.LFO, c.Depth
		target := string(c.Target)
		attack, decay, sustain, release := c.Attack, c.Decay, c.Sustain, c.Release
		chs = append(chs, SessionChannel{
			Name: &name, Freq: &freq, Gain: &gain, Pan: &pan, Phase: &phase,
			Wave: &wave, Mute: &mute, Glide: &glide,
			LFO: &lfo, LFODepthSnake: &depth, LFOTgtSnake: &target,
			Attack: &attack, Decay: &decay, Sustain: &sustain, Release: &release,
		})
	}
	env := EnvState{Key: m.EnvSpec().Key, Amount: m.EnvAmount}
	return SavedState{V: &v, Master: &m.Master, Channels: chs, Env: &env}
}

// LoadState 清场后按会话重建通道，返回真正建立起来的数量。
// 旧会话缺字段走 Add 的默认值，所以 v1/v2 的文件读出来与引入调制前一模一样。
func (m *Mixer) LoadState(s SavedState) int {
	m.channels = nil
	m.SoloID = ""
	if s.Master != nil {
		m.Master = Clamp(*s.Master, 0, 1)
	}
	if s.Env != nil {
		m.EnvIndex = EnvIndexOf(s.Env.Key)
		m.EnvAmount = Clamp(s.Env.Amount, 0, 1)
	}
	for i := 0; i < len(s.Channels) && i < MaxChannels; i++ {
		m.Add(s.Channels[i].patch())
	}
	m.emit()
	return len(m.channels)
}

// patch 把磁盘拼写换回内部字段；on 恒为 false，等用户点播。
func (sc SessionChannel) patch() Patch {
	on := false
	depth := sc.LFODepthSnake
	if depth == nil {
		depth = sc.LFODepthCamel
	}
	target := sc.LFOTgtSnake
	if target == nil {
		target = sc.LFOTgtCamel
	}
	p := Patch{
		Name: sc.Name, Freq: sc.Freq, Gain: sc.Gain, Pan: sc.Pan, Phase: sc.Phase,
		Mute: sc.Mute, Glide: sc.Glide, On: &on,
		LFO: sc.LFO, Depth: depth,
		Attack: sc.Attack, Decay: sc.Decay, Sustain: sc.Sustain, Release: sc.Release,
	}
	if sc.Wave != nil {
		w := Wave(*sc.Wave)
		p.Wave = &w
	}
	if target != nil {
		t := Target(*target)
		p.Target = &t
	}
	return p
}

// SaveSessionJSON 落盘；调用方给数据目录（mygo.App.Path(PathUserData) 或测试临时目录）。
func SaveSessionJSON(dir string, m *Mixer) error {
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(m.ToState(), "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, SessionFile), append(raw, '\n'), 0o644)
}

// LoadSessionJSON 读回会话：文件不存在返回 false 而非错误，界面据此决定要不要提示。
func LoadSessionJSON(dir string, m *Mixer) (bool, error) {
	if dir == "" {
		return false, nil
	}
	raw, err := os.ReadFile(filepath.Join(dir, SessionFile))
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	var s SavedState
	if err := json.Unmarshal(raw, &s); err != nil {
		return false, err
	}
	return m.LoadState(s) > 0, nil
}
