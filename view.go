package main

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/qoder/freqmixer/internal/engine"
	"github.com/qoder/freqmixer/internal/model"
	"github.com/qoder/freqmixer/internal/music"
)

// 视图层：只读模型、只往模型写补丁，自己不存第二份真值。
//
// 排版按"窄屏优先"：手机上一条竖流从上往下滚，桌面宽屏再拆成两列。
// 分节标题一律用三版共用的本地化键，原生壳不往里加新词——
// 键表是生成物，多一条就得三版一起补译，不值得为一层壳去做。
//
// 触控高度 44 DIP 是这版换原生 UI 的主要理由：网页版在手机上靠浏览器缩放
// 硬撑，滑杆和按钮挤在一起点不准。

const (
	// twoColAt 看的是内容宽度，不是窗口宽度：默认窗口 1000 宽，去掉滚动条和
	// 左右留白就不到 1000 了，阈值写 1000 等于让双栏永远不出现。
	// 760 是"每栏还塞得下一条标签+一根滑杆+一个读数"的下限，横屏平板过线、竖屏手机不过线。
	twoColAt = 760
	touchRow = 44
)

func (a *App) view(c *ui.Context) {
	t := c.Theme()
	width, _ := c.Size()
	if a.prefs.Zoom > 0 && a.prefs.Zoom != 1 {
		c.SetZoom(float32(a.prefs.Zoom))
	}
	_ = a.meterLevel()

	ui.Column(c).Fill().Gap(0).Children(func() {
		a.header(c, t, width)
		// Scroll 要 FillWidth + Grow：只给 Grow 时宽度按内容算，
		// 里面的 FillWidth 就成了自我循环，整列会顶出窗口右缘；
		// 只给 Fill 又把整扇窗口的高度算给自己，顶栏和页脚会被内容盖住。
		ui.Scroll(c).FillWidth().Grow(1).Children(func() {
			body := ui.Column(c).FillWidth().Grow(1).Gap(t.Space(3)).Padding(t.Space(2))
			body.Children(func() {
				if width >= twoColAt {
					ui.Row(c).FillWidth().Gap(t.Space(3)).AlignItems(ui.Start).Children(func() {
						a.channelsSection(c, t).Grow(3)
						ui.Divider(c).Vertical()
						ui.Column(c).Grow(2).Gap(t.Space(3)).Children(func() {
							a.presetsSection(c, t)
							a.spaceSection(c, t)
							a.mediaSection(c, t)
							a.settingsSection(c, t)
						})
					})
					return
				}
				a.channelsSection(c, t).FillWidth()
				a.presetsSection(c, t)
				a.spaceSection(c, t)
				a.mediaSection(c, t)
				a.settingsSection(c, t)
			})
		})
		a.footer(c, t)
	})
	if a.help {
		a.helpSheet(c, t)
	}
	a.shortcuts(c)
	a.keepAlive(c)
}

// section 是"标题 + 内容"的统一外壳，保证每节的间距和字号一致。
func (a *App) section(c *ui.Context, t *ui.Theme, title string, fn func()) ui.Element {
	col := ui.Column(c).FillWidth().Gap(t.Space(2))
	col.Children(func() {
		ui.Text(c, title).Bold().Wrap()
		fn()
	})
	return col
}

// ---------- 顶栏 ----------

func (a *App) header(c *ui.Context, t *ui.Theme, width float32) {
	ui.Column(c).FillWidth().Gap(t.Space(1)).Padding(t.Space(2), t.Space(2), 0).Children(func() {
		ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, model.T("app.title", nil)).FontSize(t.FontSize * 1.2).Bold().Wrap()
			ui.Spacer(c).Grow(1)
			ui.Meter(c, a.meterLevel(), 0, 1, nil).Width(96).
				Label(model.T("ui.master", nil))
			if ui.Button(c, model.T("help.button", nil)).MinHeight(touchRow).
				Label(model.T("help.button_aria", nil)).Clicked() {
				a.help = true
				a.repaint()
			}
		})
		ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
			a.transport(c, t, width < twoColAt)
		})
	})
}

func (a *App) transport(c *ui.Context, t *ui.Theme, compact bool) {
	label := model.T("ui.play", nil)
	if a.playing() {
		label = model.T("ui.pause", nil)
	}
	if ui.PrimaryButton(c, label).MinHeight(touchRow).Clicked() {
		a.toggle()
	}
	if ui.Button(c, model.T("ui.stop", nil)).MinHeight(touchRow).
		Disabled(!a.playing()).Clicked() {
		a.stop()
	}
	ui.Divider(c).Vertical()
	if ui.Button(c, model.T("ui.start_all", nil)).MinHeight(touchRow).
		Disabled(a.mixer.Size() == 0).Clicked() {
		a.mixer.StartAll()
		a.note(model.TPlural("cli.start_done", a.mixer.ActiveCount(),
			map[string]string{"n": model.N(a.mixer.ActiveCount())}))
	}
	if ui.Button(c, model.T("ui.stop_all", nil)).MinHeight(touchRow).
		Disabled(a.mixer.Size() == 0).Clicked() {
		a.mixer.StopAll()
		a.note(model.TPlural("cli.stop_done", a.mixer.Size(),
			map[string]string{"n": model.N(a.mixer.Size())}))
	}
	if ui.Button(c, model.T("ui.add_channel", nil)).MinHeight(touchRow).
		Disabled(a.mixer.Size() >= model.MaxChannels).Clicked() {
		a.addChannel()
	}
	if !compact {
		ui.Spacer(c).Grow(1)
		ui.Textf(c, "%d / %d", a.mixer.ActiveCount(), a.mixer.Size()).TextColor(t.TextMuted)
	}
}

func (a *App) toggle() {
	if a.playing() {
		a.player.Pause()
		a.note(model.TPlural("cli.stop_done", a.mixer.ActiveCount(),
			map[string]string{"n": model.N(a.mixer.ActiveCount())}))
		a.syncFocus()
		return
	}
	a.player.Play()
	a.note(model.TPlural("cli.start_done", a.mixer.ActiveCount(),
		map[string]string{"n": model.N(a.mixer.ActiveCount())}))
	a.syncFocus()
}

func (a *App) stop() {
	a.player.Stop()
	a.level = 0
	a.note(model.TPlural("cli.stop_done", a.mixer.Size(),
		map[string]string{"n": model.N(a.mixer.Size())}))
	a.syncFocus()
}

// ---------- 页脚 ----------

// footerLine 优先显示刚发生的动作，其次显示"你听到的和界面写的为什么不一致"：
// 安卓上是被别人抢了焦点，各平台上是根本没打开系统音频设备。
// 都没有时才回到引擎状态——静止时"有几路在响"，播放时采样率。
func (a *App) footerLine() string {
	if a.statusVisible() {
		return a.status
	}
	if key := a.focus.NoticeKey(); key != "" {
		return model.T(key, nil)
	}
	// 播着却出声通路没开：这一句是唯一能说"为什么没声音"的地方。
	if err := a.playbackErr(); err != "" {
		return err
	}
	code := model.Locale()
	if a.playing() {
		return model.T("stage.running", map[string]string{
			"rate": model.Num(engine.Rate/1000, 0, code),
		})
	}
	if a.mixer.Size() == 0 && a.mixer.LoadedMediaCount() == 0 {
		return model.T("stage.idle", nil)
	}
	return model.T("stage.counts", map[string]string{
		"active": model.N(a.mixer.ActiveCount()),
		"total":  model.N(a.mixer.Size()),
		"media":  model.N(a.mixer.LoadedMediaCount()),
		"slots":  model.N(model.MediaSlotCount),
		"max":    model.N(model.MaxChannels),
	})
}

func (a *App) footer(c *ui.Context, t *ui.Theme) {
	ui.Row(c).FillWidth().Gap(t.Space(2)).Padding(t.Space(1), t.Space(2)).Children(func() {
		ui.Text(c, a.footerLine()).FontSize(t.FontSize * 0.85).
			TextColor(t.TextMuted).Wrap().Grow(1)
		ui.Text(c, AppVersion).FontSize(t.FontSize * 0.85).TextColor(t.TextMuted)
	})
}

// ---------- 通道 ----------

func (a *App) channelsSection(c *ui.Context, t *ui.Theme) ui.Element {
	title := model.T("cli.state.channels", map[string]string{
		"active": model.N(a.mixer.ActiveCount()),
		"total":  model.N(a.mixer.Size()),
		"max":    model.N(model.MaxChannels),
	})
	return a.section(c, t, title, func() {
		chs := a.mixer.Channels()
		if len(chs) == 0 {
			ui.Text(c, model.T("cli.state.empty", nil)).Wrap().TextColor(t.TextMuted)
			return
		}
		for _, ch := range chs {
			a.channelCard(c, t, ch)
		}
	})
}

func (a *App) channelCard(c *ui.Context, t *ui.Theme, ch *model.Channel) {
	noise := model.IsNoise(ch.Wave)
	// Key 按通道 id 钉住身份：删掉中间一路时，剩下卡片的滑杆状态不会串到别的路上。
	ui.Column(c.Key(ch.ID)).FillWidth().Gap(t.Space(1)).Padding(t.Space(2)).Radius(t.Radius).
		Border(1, t.Border).Background(t.Surface).Children(func() {
		a.cardHead(c, t, ch)
		if noise {
			ui.Text(c, model.T("card.band_full", nil)).Wrap().TextColor(t.TextMuted)
		} else {
			a.freqRow(c, t, ch)
		}
		a.gainRow(c, t, ch)
		a.panRow(c, t, ch)
		if !noise {
			a.phaseRow(c, t, ch)
		}
		if a.card[ch.ID] {
			a.modRows(c, t, ch, noise)
		}
	})
}

func (a *App) cardHead(c *ui.Context, t *ui.Theme, ch *model.Channel) {
	ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
		on := ch.On
		ui.Switch(c, &on).Label(model.T("cli.on", nil))
		if on != ch.On {
			a.mixer.Update(ch.ID, model.Patch{On: ptr(on)})
		}
		name := ch.Name
		input := ui.EditableText(c, &name).Grow(1).Label(model.T("ui.channel_name", nil))
		if input.Changed() && name != ch.Name {
			a.mixer.Update(ch.ID, model.Patch{Name: &name})
		}
		if ui.Button(c, model.T("ui.solo", nil)).MinHeight(touchRow - 10).
			Tooltip(model.T("card.solo_tip", nil)).Selected(a.mixer.SoloID == ch.ID).Clicked() {
			a.mixer.SetSolo(ch.ID)
		}
		if ui.Button(c, model.T("ui.mute", nil)).MinHeight(touchRow - 10).
			Tooltip(model.T("card.mute_tip", nil)).Selected(ch.Mute).Clicked() {
			a.mixer.Update(ch.ID, model.Patch{Mute: ptr(!ch.Mute)})
		}
		if ui.Button(c, "▾").MinWidth(touchRow).
			Tooltip(model.T("card.mod_tip", nil)).Clicked() {
			a.card[ch.ID] = !a.card[ch.ID]
		}
		if ui.Button(c, "×").MinWidth(touchRow).Label(model.T("card.del_tip", nil)).Clicked() {
			a.mixer.Remove(ch.ID)
			delete(a.card, ch.ID)
		}
	})
}

func (a *App) freqRow(c *ui.Context, t *ui.Theme, ch *model.Channel) {
	// 滑杆走 0..1000 的对数位置，和另两版同一条映射：
	// 直接把 20..20000 交给线性滑杆，低音区会被挤在末端几个像素里，八度听不出差别。
	pos := model.FreqToPos(ch.Freq)
	ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, model.T("ui.freq", nil)).MinWidth(a.labelX(t))
		if ui.Slider(c, &pos, 0, 1000).Grow(1).Tooltip(model.T("card.freq_tip", nil)).Changed() {
			f := model.PosToFreq(pos)
			a.mixer.Update(ch.ID, model.Patch{Freq: &f})
		}
		ui.Text(c, a.freqText(ch.Freq)).MinWidth(74)
		if ui.Button(c, "◀").MinWidth(touchRow).
			Tooltip(model.T("card.octave_down", nil)).Clicked() {
			a.octave(ch.ID, false)
		}
		if ui.Button(c, "▶").MinWidth(touchRow).
			Tooltip(model.T("card.octave_up", nil)).Clicked() {
			a.octave(ch.ID, true)
		}
	})
}

func (a *App) gainRow(c *ui.Context, t *ui.Theme, ch *model.Channel) {
	gain := ch.Gain
	ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, model.T("ui.gain", nil)).MinWidth(a.labelX(t))
		if ui.Slider(c, &gain, 0, 1).Grow(1).Changed() {
			a.mixer.Update(ch.ID, model.Patch{Gain: &gain})
		}
		ui.Text(c, model.Num(gain*100, 0, model.Locale())+"%").MinWidth(50)
	})
}

func (a *App) panRow(c *ui.Context, t *ui.Theme, ch *model.Channel) {
	pan := ch.Pan
	ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, model.T("ui.pan", nil)).MinWidth(a.labelX(t))
		if ui.Slider(c, &pan, -1, 1).Grow(1).Changed() {
			a.mixer.Update(ch.ID, model.Patch{Pan: &pan})
		}
		ui.Text(c, model.Signed(pan, 2, model.Locale())).MinWidth(50)
	})
}

func (a *App) phaseRow(c *ui.Context, t *ui.Theme, ch *model.Channel) {
	phase := ch.Phase
	ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, model.T("ui.phase", nil)).MinWidth(a.labelX(t))
		if ui.Slider(c, &phase, 0, model.PhaseMax).Grow(1).
			Tooltip(model.T("card.phase_tip", nil)).Changed() {
			a.mixer.Update(ch.ID, model.Patch{Phase: &phase})
		}
		ui.Text(c, model.Num(phase, 0, model.Locale())+"°").MinWidth(50)
	})
}

// modRows 是展开后才出现的调制区：波形、滑音、LFO、ADSR。
func (a *App) modRows(c *ui.Context, t *ui.Theme, ch *model.Channel, noise bool) {
	ui.Divider(c)
	ui.Text(c, model.T("card.mod_title", nil)).Bold()
	wave := model.T("wave."+string(ch.Wave), nil)
	ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
		if ui.Select(c, &wave, a.waveOptions()).Grow(1).
			Label(model.T("card.mod_title", nil)).Changed() {
			i := a.indexOf(a.waveOptions(), wave)
			if i < 0 {
				return
			}
			w := model.Waves[clampInt(i, len(model.Waves))]
			a.mixer.Update(ch.ID, model.Patch{Wave: &w})
		}
		glide := ch.Glide
		if ui.Checkbox(c, &glide, model.T("card.glide", nil)).
			Tooltip(model.T("card.glide_tip", nil)).Changed() {
			a.mixer.Update(ch.ID, model.Patch{Glide: &glide})
		}
	})
	rate := ch.LFO
	ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, model.T("ui.lfo_rate", nil)).MinWidth(a.labelX(t))
		if ui.Slider(c, &rate, 0, model.LFORateMax).Grow(1).Changed() {
			a.mixer.Update(ch.ID, model.Patch{LFO: &rate})
		}
		ui.Text(c, model.Num(rate, 2, model.Locale())).MinWidth(50)
	})
	depth := ch.Depth
	ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, model.T("ui.lfo_depth", nil)).MinWidth(a.labelX(t))
		if ui.Slider(c, &depth, 0, 1).Grow(1).Changed() {
			a.mixer.Update(ch.ID, model.Patch{Depth: &depth})
		}
		// 摆动对象按序号走分段按钮：两项之间点一下就好，不必开下拉。
		sel := indexOfList(model.Targets, ch.Target)
		if ui.Segmented(c, &sel, a.targetOptions()...).Disabled(noise).Changed() {
			tg := model.Targets[clampInt(sel, len(model.Targets))]
			a.mixer.Update(ch.ID, model.Patch{Target: &tg})
		}
	})
	for _, st := range a.stages(ch) {
		v := st.value
		ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, model.T(st.key, nil)).MinWidth(a.labelX(t))
			if ui.Slider(c, &v, 0, st.hi).Grow(1).Changed() {
				a.mixer.Update(ch.ID, st.patch(v))
			}
			ui.Text(c, model.Num(v, 2, model.Locale())).MinWidth(50)
		})
	}
}

type stageRow struct {
	key   string
	value float64
	hi    float64
	patch func(float64) model.Patch
}

func (a *App) stages(ch *model.Channel) []stageRow {
	return []stageRow{
		{"ui.attack", ch.Attack, model.EnvStageMax, func(v float64) model.Patch { return model.Patch{Attack: &v} }},
		{"ui.decay", ch.Decay, model.EnvStageMax, func(v float64) model.Patch { return model.Patch{Decay: &v} }},
		{"ui.sustain", ch.Sustain, 1, func(v float64) model.Patch { return model.Patch{Sustain: &v} }},
		{"ui.release", ch.Release, model.EnvStageMax, func(v float64) model.Patch { return model.Patch{Release: &v} }},
	}
}

// ---------- 预设 ----------

// presetsSection 用 CLI 那行 "序号) 名称 —— 说明" 当按钮文案：
// 二十条预设塞进下拉框，说明就只剩悬停才看得见，而"选哪条"恰恰是最需要说明的地方。
// 当前组合正好等于某条预设时把它点亮，手改过任何一个滑杆就全部熄灭——
// 熄灭本身就是"你已经不在预设上了"的答案，不需要额外造一条"自定义"文案。
func (a *App) presetsSection(c *ui.Context, t *ui.Theme) {
	a.section(c, t, model.T("cli.preset.list_title", nil), func() {
		ids := a.presetIDs()
		hit := a.selectedPreset()
		for i, id := range ids {
			// 底色那几档点开后会现算一段生成音轨挂进媒体槽，和"只摆振荡器"的普通预设不是一回事。
			bed := music.Has(id)
			line := strings.TrimSpace(model.T("cli.preset.list_row", map[string]string{
				"n":     model.N(i + 1),
				"label": model.T("preset."+id+".label", nil),
				"hint":  model.T("preset."+id+".hint", nil),
			}))
			btn := ui.Row(c.Key(id)).FillWidth().Gap(t.Space(2)).Padding(t.Space(1), t.Space(2)).
				Radius(t.Radius).MinHeight(touchRow).AlignItems(ui.Center).
				Cursor(ui.CursorPointer)
			if id == hit {
				btn.Background(t.Selection)
			} else if bed {
				btn.Background(t.Surface)
			} else {
				btn.Border(1, t.Border)
			}
			btn.Children(func() {
				ui.Text(c, line).Wrap().AlignSelf(ui.Start)
			})
			if btn.Clicked() {
				a.applyPresetAt(i)
			}
		}
	})
}

// ---------- 环境 ----------

func (a *App) spaceSection(c *ui.Context, t *ui.Theme) {
	a.section(c, t, model.T("env.panel_title", nil), func() {
		opts := a.envOptions()
		sel := a.labelAt(opts, a.mixer.EnvIndex)
		if ui.Select(c, &sel, opts).FillWidth().MinHeight(touchRow).
			Label(model.T("ui.env_aria", nil)).Changed() {
			a.mixer.SetEnvIndex(a.indexOf(opts, sel))
		}
		ui.Text(c, model.T("env."+a.mixer.EnvSpec().Key+".hint", nil)).Wrap().
			TextColor(t.TextMuted)
		amount := a.mixer.EnvAmount
		ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, model.T("ui.amount", nil)).MinWidth(a.labelX(t))
			if ui.Slider(c, &amount, 0, 1).Grow(1).Changed() {
				a.mixer.SetEnvAmount(amount)
			}
			ui.Text(c, model.Num(amount*100, 0, model.Locale())+"%").MinWidth(50)
		})
		ui.Text(c, a.envInfo()).Wrap().FontSize(t.FontSize * 0.9).TextColor(t.TextMuted)
	})
}

// ---------- 外部音频 ----------

func (a *App) mediaSection(c *ui.Context, t *ui.Theme) {
	a.section(c, t, model.T("media.panel_title", nil), func() {
		ui.Text(c, model.T("help.media.p1", nil)).Wrap().TextColor(t.TextMuted)
		for slot := 0; slot < model.MediaSlotCount; slot++ {
			a.mediaCard(c, t, slot)
		}
	})
}

func (a *App) mediaCard(c *ui.Context, t *ui.Theme, slot int) {
	md := a.mixer.MediaAt(slot)
	loaded := a.mixer.HasMedia(slot)
	ui.Column(c.Key("media"+strconv.Itoa(slot))).FillWidth().Gap(t.Space(1)).
		Padding(t.Space(2)).Radius(t.Radius).
		Border(1, t.Border).Children(func() {
		// 装载按钮直接把自己的现状当文案：没文件时写"未加载文件"，点它就是把
		// 这件事改掉；有文件时写文件名，和浏览器那个 <input type=file> 同套路。
		// 键表里没有"选择文件"这条界面词，与其为壳造词条，不如用现状说话。
		pick := model.T("media.none", nil)
		if loaded {
			if id := a.engine.GeneratedID(slot); id != "" {
				// 生成音轨不落盘，把 "music:rock" 这种内部标记摆到界面上只会让人
				// 以为在读一个不存在的文件，这里直接报本地化曲名。
				pick = model.T("preset."+id+".label", nil)
			} else {
				pick = filepath.Base(a.engine.MediaPath(slot))
			}
		} else if a.pick[slot] {
			pick = model.T("media.decoding", nil)
		}
		ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
			ui.Textf(c, "%d", slot+1).Bold()
			if ui.Button(c, pick).Grow(1).MinHeight(touchRow).MaxLines(1).
				Disabled(a.pick[slot]).Clicked() {
				a.chooseMedia(slot)
			}
			if ui.Button(c, model.T("media.tab_empty", nil)).MinHeight(touchRow).
				Tooltip(model.T("cli.media.detached", map[string]string{
					"n": model.N(slot + 1),
				})).Disabled(!loaded).Clicked() {
				a.unloadMedia(slot)
			}
			if ui.Button(c, model.T("ui.solo", nil)).MinHeight(touchRow).
				Selected(a.mixer.SoloID == model.MediaID(slot)).Clicked() {
				a.mixer.SetSolo(model.MediaID(slot))
			}
		})
		gain, pan, mute := md.Gain, md.Pan, md.Mute
		ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, model.T("ui.gain", nil)).MinWidth(a.labelX(t))
			changed := ui.Slider(c, &gain, 0, 1).Grow(1).Changed()
			if ui.Slider(c, &pan, -1, 1).Grow(1).
				Tooltip(model.T("ui.pan", nil)).Changed() {
				changed = true
			}
			if ui.Checkbox(c, &mute, model.T("ui.mute", nil)).Changed() {
				changed = true
			}
			if changed {
				a.mixer.UpdateMedia(slot, &gain, &pan, &mute)
			}
		})
	})
}

// ---------- 界面设置 ----------

func (a *App) settingsSection(c *ui.Context, t *ui.Theme) {
	a.section(c, t, model.T("ui.locale_aria", nil), func() {
		opts := model.LocaleNamesList()
		sel := a.labelAt(opts, a.localeIndex())
		if ui.Select(c, &sel, opts).FillWidth().MinHeight(touchRow).Changed() {
			a.setLocaleByLabel(sel)
		}
		// 方向由语言决定，这里只报当前是哪一边：MyGo 会整窗镜像，不需要界面自己翻。
		dir := model.T("ui.dir_ltr", nil)
		if c.Direction() == ui.RightToLeft {
			dir = model.T("ui.dir_rtl", nil)
		}
		ui.Text(c, model.T("ui.dir_aria", nil)+" · "+dir).Wrap().TextColor(t.TextMuted)

		master := a.mixer.Master
		ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, model.T("ui.master", nil)).MinWidth(a.labelX(t))
			if ui.Slider(c, &master, 0, 1).Grow(1).Changed() {
				a.mixer.SetMaster(master)
			}
			ui.Text(c, model.Num(master*100, 0, model.Locale())+"%").MinWidth(50)
		})
		// 缩放是这版要解决的第二件事：原生 UI 按 DIP 排版，手机上看清仍嫌小时
		// 由用户自己放大，矢量重绘不会糊。
		// 这一行不配文字标签，用"A … A + 百分比"这套通用图标语言：
		// 键表里没有"界面缩放"，为一层壳在十二种语言里生造翻译不值得。
		zoom := a.prefs.Zoom
		ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "A").FontSize(t.FontSize * 0.8)
			if ui.Slider(c, &zoom, 0.8, 2.5).Grow(1).Changed() {
				a.prefs.Zoom = zoom
				a.savePrefs()
			}
			ui.Text(c, "A").FontSize(t.FontSize * 1.4)
			ui.Text(c, strconv.Itoa(int(zoom*100))+"%").MinWidth(50)
		})
		// 没有"保存"按钮：关窗、退出、Cmd+S 都会落盘，这里只报东西落在哪儿。
		ui.Text(c, model.T("cli.session.path", map[string]string{"path": a.sessionPath()})).
			Wrap().FontSize(t.FontSize * 0.9).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(t.Space(1)).Children(func() {
			// 清空全部：按钮文字借用"删除通道"这条现成译文，具体范围写在悬停里。
			gone := model.T("cli.remove.all_done", map[string]string{"n": model.N(a.mixer.Size())})
			if ui.Button(c, model.T("card.del_tip", nil)).MinHeight(touchRow).
				Tooltip(gone).Disabled(a.mixer.Size() == 0).Clicked() {
				a.mixer.Clear()
				a.card = map[string]bool{}
				a.note(gone)
			}
		})
	})
}

// ---------- 帮助 ----------

func (a *App) helpSheet(c *ui.Context, t *ui.Theme) {
	ui.Modal(c, &a.help, func() {
		ui.Column(c).Gap(t.Space(2)).Padding(t.Space(3)).Radius(t.Radius).
			MaxWidth(620).Background(t.Surface).Children(func() {
			ui.Text(c, model.T("help.title", nil)).Bold().FontSize(t.FontSize * 1.2)
			ui.Scroll(c).MaxHeight(460).Children(func() {
				ui.Column(c).FillWidth().Gap(t.Space(2)).Children(func() {
					a.helpSection(c, t, "help.intro", "help.quick.title",
						"help.quick.p1", "help.quick.p2", "help.quick.p3")
					a.helpSection(c, t, "", "help.osc.title", "help.osc.p1", "help.osc.p2")
					a.helpSection(c, t, "", "help.noise.title", "help.noise.p1")
					a.helpSection(c, t, "", "help.mod.title",
						"help.mod.p1", "help.mod.p2", "help.mod.p3", "help.mod.p4")
					a.helpSection(c, t, "", "help.env.title", "help.env.p1")
					a.helpSection(c, t, "", "help.media.title", "help.media.p1", "help.media.p2")
					a.helpSection(c, t, "", "help.lang.title", "help.lang.p1", "help.lang.p2")
					a.helpSection(c, t, "", "help.session.title",
						"help.session.p1", "help.session.p2", "help.session.p3")
					a.helpSection(c, t, "", "help.safe.title", "help.safe.p1")
				})
			})
			ui.Button(c, model.T("help.close", nil)).MinHeight(touchRow).FillWidth()
		})
	})
}

// helpSection 第一个参数是引言（只在最上面一节给），其余是正文段落。
func (a *App) helpSection(c *ui.Context, t *ui.Theme, intro, title string, paras ...string) {
	if intro != "" {
		ui.Text(c, model.T(intro, nil)).Wrap().TextColor(t.TextMuted).LineHeight(1.35)
	}
	ui.Text(c, model.T(title, nil)).Bold()
	for _, p := range paras {
		ui.Text(c, model.T(p, nil)).Wrap().TextColor(t.TextMuted).LineHeight(1.35)
	}
}

// ---------- 小工具 ----------

func (a *App) labelAt(opts []string, i int) string {
	if len(opts) == 0 {
		return ""
	}
	return opts[clampInt(i, len(opts))]
}

func indexOfList[T comparable](list []T, want T) int {
	for i, v := range list {
		if v == want {
			return i
		}
	}
	return 0
}

func clampInt(i, n int) int {
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

func (a *App) localeIndex() int { return a.indexOf(model.Locales, a.localeCode()) }

func (a *App) localeCode() string {
	if a.prefs.Locale != "" {
		return a.prefs.Locale
	}
	return model.Locale()
}

func (a *App) setLocaleByLabel(name string) {
	names := model.LocaleNamesList()
	i := a.indexOf(names, name)
	if i < 0 || i >= len(model.Locales) {
		return
	}
	a.applyLocale(model.Locales[i])
	a.savePrefs()
}

func (a *App) waveOptions() []string {
	out := make([]string, 0, len(model.Waves))
	for _, w := range model.Waves {
		out = append(out, model.T("wave."+string(w), nil))
	}
	return out
}

func (a *App) targetOptions() []string {
	out := make([]string, 0, len(model.Targets))
	for _, tg := range model.Targets {
		out = append(out, model.T("mod.target."+string(tg), nil))
	}
	return out
}

func (a *App) freqText(hz float64) string {
	code := model.Locale()
	if hz >= 1000 {
		return model.Num(hz/1000, 2, code) + " kHz"
	}
	return model.Num(hz, 0, code) + " Hz"
}

// labelX 给左侧字段名一个统一宽度，滑杆才会在各卡片之间对齐成一条线。
func (a *App) labelX(t *ui.Theme) float32 { return t.Space(14) }
