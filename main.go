// Command freq-mixer 是频率混音器的 MyGo 原生版：
// 不用 WebView，也不是游戏引擎，一套 Go 代码在 Windows / macOS / Linux / Android
// 上用平台自己的控件画同一个界面。
//
// 分层沿用另两版的 MVC 口径：
//
//	model   —— 状态与规则（与 Web/Godot 逐字节对拍）
//	engine  —— audio.Decoder 实现的实时混音通路
//	main    —— 这一层：把模型的状态映射成控件，把控件的改动写回模型
//
// 界面不持有第二份真值。每帧从 *model.Channel 取值喂给控件，控件回报"用户改了"
// 时再通过 Mixer.Update 写回去，于是预设、会话、CLI 的改动总能立刻反映到屏幕上。
package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"github.com/qoder/freqmixer/internal/engine"
	"github.com/qoder/freqmixer/internal/model"
	"github.com/qoder/freqmixer/internal/music"

	// 只登记格式，不调用它们的符号。这三个解码器分别是 Apache-2.0、
	// Unlicense、MIT —— 都不传染。LGPL 的 audio/aac 与它依赖的 mp4 一律不碰。
	_ "github.com/egoist/mygo/audio/flac"
	_ "github.com/egoist/mygo/audio/mp3"
	_ "github.com/egoist/mygo/audio/vorbis"
)

// AppVersion 与 mygo.json 的 version 一致，页脚显示。
const AppVersion = "1.0.0"

// prefsName 存的是"这一版壳"的界面偏好：缩放、语言。
// 混音本身在 freq-mixer-session.json 里，那文件是三版共用的，不往里掺私货。
const prefsName = "freq-mixer-prefs.json"

type prefs struct {
	Zoom   float64 `json:"zoom"`
	Locale string  `json:"locale"`
}

// App 是控制层：握着模型、引擎、播放器，外加只在屏幕上活着的界面状态。
type App struct {
	mixer  *model.Mixer
	engine *engine.Engine
	player *audio.Player
	focus  *model.Focus
	win    *mygo.Window
	unsub  func()

	prefs  prefs
	help   bool
	status string
	born   time.Time

	// 电平表：引擎只在真出声的块里更新峰值，停播后由这里按时间衰减，
	// 否则指针会冻在最后一下上。
	level float64
	// pick[slot] 为真表示该槽的原生文件选择器还开着。
	pick [model.MediaSlotCount]bool
	// card[id] 记住哪几路通道展开了调制面板。跨帧留着，不然每帧自己关掉自己。
	card map[string]bool
	// music 记下当前挂着的生成音轨出自哪个预设。挂上之后振荡器骨架会被静音，
	// 于是"通道参数 == 预设参数"这套判据不再成立，下拉框得靠这个字段认预设。
	music string
}

func main() {
	a := New()
	mygo.App.WhenReady(a.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func New() *App {
	a := &App{
		mixer:  model.New(),
		engine: engine.New(),
		card:   map[string]bool{},
		prefs:  prefs{Zoom: 1},
		born:   time.Now(),
		level:  -1,
	}
	a.engine.SetSnapshot(a.mixer.Snapshot())
	a.focus = a.bootFocus()
	// 模型一变就推一份快照给音频线程，并请窗口重画。
	// 音频线程拿的是拷贝，所以滑杆写到一半也不会被它读走半个值。
	a.unsub = a.mixer.Subscribe(func() {
		a.engine.SetSnapshot(a.mixer.Snapshot())
		a.syncFocus()
		if a.win != nil {
			a.win.Invalidate()
		}
	})
	return a
}

// bootFocus 装配安卓音频焦点策略。桌面上没有原生桥（SetBridge 从没被调过），
// 整套逻辑照跑但一个系统调用都不发——手机上才有的礼貌，不该在桌面上凭空长出副作用。
//
// 与 Web 版 mixer-controller.bootFocus 同口径：策略一动就把比例贴到输出层、把界面催一帧。
func (a *App) bootFocus() *model.Focus {
	f := &model.Focus{}
	f.OnSilence = func() { a.focusSilence() }
	f.OnStateChanged = func() {
		a.engine.SetFocusScale(f.OutputScale())
		a.repaint()
	}
	return f
}

// syncFocus 把"现在有没有（或马上要有）声音"这件事同步给策略层。
// 只看边沿，所以每帧调都便宜。
func (a *App) syncFocus() {
	if a.focus == nil {
		return
	}
	a.focus.SetWantSound(a.wantFocus())
}

// wantFocus 与 Web 版同判据：振荡器看有没有在响的通道，媒体看槽位是否可闻。
// Go 版一路播放器统管全部输入，所以"播放器在拉流"这一项是这儿的前提而非那儿的一些 player.paused。
func (a *App) wantFocus() bool {
	if !a.playing() {
		return false
	}
	if a.mixer.ActiveCount() > 0 {
		return true
	}
	for slot := 0; slot < model.MediaSlotCount; slot++ {
		if a.mixer.MediaAudible(slot) {
			return true
		}
	}
	return false
}

// focusSilence 是焦点被彻底或临时拿走时的停声：通道全关、播放器按停。
// 按停而不是淡出增益——再点播放时用户期望接着放，而不是"以为还在播却没声"。
func (a *App) focusSilence() {
	a.mixer.StopAll()
	if a.player != nil {
		a.player.Pause()
	}
	a.repaint()
}

// ready 在开窗之前把能恢复的都恢复：语言、上次的会话、播放器。
func (a *App) ready() {
	a.loadPrefs()
	a.applyLocale(a.prefs.Locale)
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
		ok, err := model.LoadSessionJSON(dir, a.mixer)
		switch {
		case err != nil:
			a.note(model.T("cli.error_prefix", nil) + " " + err.Error())
		case ok:
			a.note(model.TPlural("cli.session.loaded", a.mixer.Size(), map[string]string{
				"path": filepath.Join(dir, model.SessionFile),
				"n":    model.N(a.mixer.Size()),
			}))
		}
		// 首次运行铺两路参考音，与 Web 版 main.ts 同口径：
		// 空列表会让人以为程序没起来，而不是"还没加通道"。
		if a.mixer.Size() == 0 {
			a.seed()
		}
	}
	// 低延迟档：这是给人手弹的混音台，不是背景音乐播放器。
	audio.SetLatency(audio.LatencyInteractive)
	a.player = audio.NewPlayer(a.engine)
	a.syncFocus()

	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title:     model.T("app.title", nil),
		Width:     1000,
		Height:    740,
		MinWidth:  340,
		MinHeight: 480,
		Content:   ui.View(a.view),
		// 记住窗口大小与位置：手机全屏、桌面分屏都靠它。
		StateKey: "freq-mixer/main",
	})
	a.win.OnClose(func(e *mygo.CloseEvent) { a.focus.Release(); a.persist() })
	// 退出前也存一次：桌面上更多是 Cmd+Q / 直接杀进程，不一定经过关窗。
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) { a.focus.Release(); a.persist() })
}

// sessionPath 是混音会话落盘的位置；取不到用户目录时返回 ""。
func (a *App) sessionPath() string {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, model.SessionFile)
}

// persist 落盘界面偏好与混音会话。关窗与退出都走这里，函数本身可重复调用。
// 返回会话文件的绝对路径，好让"已保存到 …"这句提示有出处；落空时返回 ""。
func (a *App) persist() string {
	a.savePrefs()
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return ""
	}
	if err := model.SaveSessionJSON(dir, a.mixer); err != nil {
		log.Printf("会话没存下: %v", err)
		return ""
	}
	return filepath.Join(dir, model.SessionFile)
}

// seed 铺一高一低两路参考音，让首屏就有东西可看、可听。
// 名称取当前语言的译文：切换语言后新建的通道会跟着新语言命名。
func (a *App) seed() {
	on := true
	seed := []struct {
		key  string
		freq float64
		gain float64
		wave model.Wave
	}{
		{"seed.channel_1", 440, 0.7, model.WaveSine},
		{"seed.channel_2", 220, 0.45, model.WaveTriangle},
	}
	for _, s := range seed {
		name := model.T(s.key, nil)
		w := s.wave
		if _, err := a.mixer.Add(model.Patch{
			Name: &name, Freq: &s.freq, Gain: &s.gain, Wave: &w, On: &on,
		}); err != nil {
			return
		}
	}
}

// ---------- 通道动作 ----------

func (a *App) addChannel() {
	n := a.mixer.Size() + 1
	// {n} 必须由调用方填：键文是"声部 {n}"，漏传就会把花括号原样显示在卡片上。
	name := model.T("channel.default", map[string]string{"n": model.N(n)})
	c, err := a.mixer.Add(model.Patch{Name: &name, On: ptr(true)})
	if err != nil {
		a.note(model.T("cli.add.limit", nil))
		return
	}
	a.note(model.TPlural("cli.add.done", a.mixer.Size(), map[string]string{
		"name": c.Name,
		"hz":   model.Num(c.Freq, 0, model.Locale()),
		"n":    model.N(a.mixer.Size()),
	}))
}

// octave 整倍频移：预设里的和弦靠它一键挪八度，比拖对数滑杆准。
func (a *App) octave(id string, up bool) {
	c := a.mixer.Get(id)
	if c == nil {
		return
	}
	f := c.Freq
	if up {
		f *= 2
	} else {
		f /= 2
	}
	a.mixer.Update(id, model.Patch{Freq: &f})
}

// ---------- 预设 / 环境 / 语言 ----------

func (a *App) presetIDs() []string {
	ids := make([]string, 0, len(model.Presets))
	for _, p := range model.Presets {
		ids = append(ids, p.ID)
	}
	return ids
}

func (a *App) indexOf(opts []string, want string) int {
	for i, o := range opts {
		if o == want {
			return i
		}
	}
	return -1
}

func (a *App) applyPresetAt(i int) {
	ids := a.presetIDs()
	if i < 0 || i >= len(ids) {
		return
	}
	id := ids[i]
	if !a.mixer.ApplyPreset(id) {
		a.note(model.T("cli.preset.not_found", map[string]string{"token": id}))
		return
	}
	a.note(model.TPlural("cli.preset.done", a.mixer.Size(), map[string]string{
		"n":     model.N(i + 1),
		"label": model.T("preset."+id+".label", nil),
		"count": model.N(a.mixer.Size()),
	}))
	// 四个音乐预设的正文是现算出来的：挂上生成音轨，振荡器骨架退居二线。
	if music.Has(id) {
		a.attachMusic(id)
	} else {
		a.detachMusic()
	}
}

// selectedPreset 报当前通道组合是否正好等于某个预设，供下拉显示。
func (a *App) selectedPreset() string {
	for _, id := range a.presetIDs() {
		// 挂着生成音轨时骨架是静音的，On 位天生和预设表不一致，只有这一段容忍它。
		if a.matchesPreset(id, a.music != "") {
			return id
		}
	}
	return ""
}

func (a *App) matchesPreset(id string, ignoreOn bool) bool {
	p := model.FindPreset(id)
	if p == nil || p.Channels == nil || a.mixer.Size() != len(p.Channels) {
		return false
	}
	for i, want := range p.Channels {
		got := a.mixer.Channels()[i]
		if got.Name != want.Name || got.Freq != want.Freq || got.Gain != want.Gain ||
			got.Pan != want.Pan || got.Wave != want.Wave {
			return false
		}
		if !ignoreOn && got.On != want.On {
			return false
		}
	}
	return true
}

func (a *App) envOptions() []string {
	out := make([]string, 0, len(model.Environments))
	for _, e := range model.Environments {
		out = append(out, model.T("env."+e.Key+".label", nil))
	}
	return out
}

func (a *App) applyLocale(code string) string {
	// 空值交给系统语言，别让 SetLocale 的"未知→中文"把英文机器上的老配置文件带进中文。
	if code == "" {
		code = model.ResolveLocale(mygo.App.Locale())
	}
	got := model.SetLocale(code)
	// 交给 MyGo 的语言决定整窗方向：阿拉伯语、希伯来语这些会自动镜像。
	mygo.App.SetLocale(got)
	a.prefs.Locale = got
	return got
}

// envInfo 说明这一档到底做了什么。绕过档（或强度归零）另说一句"没在处理"，
// 否则用户会把"听不出差别"当成"功能坏了"。
func (a *App) envInfo() string {
	spec := a.mixer.EnvSpec()
	if spec.Key == "bypass" || a.mixer.EnvAmount <= 0 {
		return model.T("env.bypass_info", nil)
	}
	code := model.Locale()
	return model.T("env.info", map[string]string{
		"hint": model.T("env."+spec.Key+".hint", nil),
		"rt60": model.Num(spec.Rt60, 2, code),
		"pre":  model.N(int(spec.PreDelayMs + 0.5)),
		"wet":  model.Num(model.WetLevel(spec, a.mixer.EnvAmount), 2, code),
	})
}

// shortcuts 是键盘那几个总得有的动作。空格在按钮上有焦点时被按钮自己吃掉，
// 这正是 Context.Shortcut 文档说的行为，不用特殊处理。
func (a *App) shortcuts(c *ui.Context) {
	switch {
	case c.Shortcut(0, ui.KeySpace):
		a.toggle()
	case c.Shortcut(ui.Cmd, 'r'):
		a.player.Seek(0)
	case c.Shortcut(ui.Cmd, 's'):
		a.note(model.T("cli.session.saved", map[string]string{"path": a.persist()}))
	case c.Shortcut(0, ui.KeyEscape) && a.help:
		a.help = false
		a.repaint()
	}
}

// ---------- 外部音频 ----------

// loadMedia 换一路槽的文件。先卸旧的再装新的：解码器占着句柄，
// 不换干净就会在 Windows 上把文件锁住删不掉。
func (a *App) loadMedia(slot int, path string) {
	if path == "" {
		return
	}
	a.mixer.SetMediaLoaded(slot, false)
	a.engine.UnloadMedia(slot)
	if err := a.engine.LoadMedia(slot, path); err != nil {
		a.note(model.T("media.decode_error", nil) + " " + err.Error())
		return
	}
	a.mixer.SetMediaLoaded(slot, true)
	a.note(model.T("cli.host.attached", map[string]string{
		"n":    model.N(slot + 1),
		"name": filepath.Base(path),
	}))
}

func (a *App) unloadMedia(slot int) {
	generated := a.engine.GeneratedID(slot) != ""
	a.engine.UnloadMedia(slot)
	a.mixer.SetMediaLoaded(slot, false)
	// 手动摘掉生成音轨时给振荡器骨架复电，否则界面剩一堆静音滑块，听起来像坏了。
	if generated && a.music != "" {
		a.music = ""
		a.mixer.StartAll()
	}
	a.note(model.T("cli.media.detached", map[string]string{"n": model.N(slot + 1)}))
}

// ---------- 生成音轨 ----------

// musicSlot 替生成音轨找一槽落脚：先复用已经挂着生成音轨的那一槽——换预设时
// 就该原地替换，不然连着套四个音乐预设会把四槽占满；找不到再看空槽。
// 四槽都被真实文件占着则返回 -1：套个预设不该把用户自己挂的歌挤掉。
func (a *App) musicSlot() int {
	for s := 0; s < model.MediaSlotCount; s++ {
		if a.engine.GeneratedID(s) != "" {
			return s
		}
	}
	for s := 0; s < model.MediaSlotCount; s++ {
		if !a.mixer.HasMedia(s) {
			return s
		}
	}
	return -1
}

// attachMusic 现算一段音乐塞进媒体槽，并把振荡器骨架整排静音。
//
// 这四个预设要听的是"那段音乐"——底鼓有下扫、筝有轮指、说书有字头——而不是
// 九路等频振荡器叠出来的频谱近似。骨架继续留在界面上：名称、频率、声像都在，
// 想对着听哪一层没做出来，取消静音即可。
func (a *App) attachMusic(id string) {
	slot := a.musicSlot()
	if slot < 0 {
		a.note(model.T("media.music_full", nil))
		return
	}
	tr, ok := music.For(id)
	if !ok {
		return
	}
	if err := a.engine.AttachSamples(slot, id, int(music.Rate), 2, tr.Data); err != nil {
		a.note(model.T("media.decode_error", nil) + " " + err.Error())
		return
	}
	gain, pan, mute := 1.0, 0.0, false
	a.mixer.SetMediaLoaded(slot, true)
	a.mixer.UpdateMedia(slot, &gain, &pan, &mute)
	a.mixer.StopAll()
	a.music = id
	a.note(model.T("cli.host.attached", map[string]string{
		"n":    model.N(slot + 1),
		"name": model.T("preset."+id+".label", nil),
	}))
}

// detachMusic 是换到非音乐预设时的收尾：摘下生成音轨，让振荡器重新说话。
func (a *App) detachMusic() {
	if a.music == "" {
		return
	}
	a.music = ""
	for s := 0; s < model.MediaSlotCount; s++ {
		if a.engine.GeneratedID(s) == "" {
			continue
		}
		a.engine.UnloadMedia(s)
		a.mixer.SetMediaLoaded(s, false)
	}
	a.mixer.StartAll()
}

// chooseMedia 在别的线程开系统文件选择器：Dialog.Open 要等主线程回话，
// 在视图函数里直接调会把界面钉死。回来后再 hop 回主线程改状态。
func (a *App) chooseMedia(slot int) {
	if a.pick[slot] || a.win == nil {
		return
	}
	a.pick[slot] = true
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  model.T("media.panel_title", nil),
			Filters: []mygo.FileFilter{{
				Name:       "Audio",
				Extensions: []string{"wav", "mp3", "flac", "ogg"},
				MIMETypes:  []string{"audio/*"},
			}},
		})
		a.win.Update(func() {
			a.pick[slot] = false
			switch {
			case err != nil:
				a.note(model.T("cli.error_prefix", nil) + " " + err.Error())
			case len(paths) > 0:
				a.loadMedia(slot, paths[0])
			}
		})
	}()
}

// ---------- 界面偏好 ----------

func (a *App) prefsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, prefsName), nil
}

func (a *App) loadPrefs() {
	path, err := a.prefsPath()
	if err != nil {
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		// 首次运行没有这个文件，是常态不是错误。
		if a.prefs.Locale == "" {
			a.prefs.Locale = model.ResolveLocale(mygo.App.Locale())
		}
		return
	}
	if err := json.Unmarshal(raw, &a.prefs); err != nil {
		a.prefs = prefs{Zoom: 1, Locale: model.ResolveLocale(mygo.App.Locale())}
	}
	if a.prefs.Zoom < 0.5 || a.prefs.Zoom > 4 {
		a.prefs.Zoom = 1
	}
}

func (a *App) savePrefs() {
	path, err := a.prefsPath()
	if err != nil {
		return
	}
	raw, err := json.MarshalIndent(a.prefs, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, raw, 0o644)
}

// ---------- 杂项 ----------

// note 把一句话挂到页脚，视图按 a.born 决定它还亮不亮。
func (a *App) note(msg string) {
	a.status = msg
	a.born = time.Now()
}

// repaint 另请一帧。状态是在这一帧的绘制过程中改的，不主动 invalidate 就得等
// 下一次输入才看得见——静止界面上的帮助层会因此永远不出现。
func (a *App) repaint() {
	if a.win != nil {
		a.win.Invalidate()
	}
}

// keepAlive 只在还有东西会自己动的时候请下一帧：
// 播放中的电平表、还没过期的提示语。静止的界面不该烧 CPU。
func (a *App) keepAlive(c *ui.Context) {
	if a.playing() || a.statusVisible() || a.pickBusy() {
		c.After(60 * time.Millisecond)
	}
}

func (a *App) playing() bool { return a.player != nil && a.player.Playing() }

// playbackErr 报出声通路的毛病，没有则空串。只在播放器真在拉流时问一句：
// 没点播放之前"设备没打开"不算故障，摆到页脚上只是噪音。
// 页脚原先那句"48 kHz 运行中"在这种机器上是句假话，这里把它顶掉。
func (a *App) playbackErr() string {
	if !a.playing() {
		return ""
	}
	if err := audio.Err(); err != nil {
		return model.T("cli.error_prefix", nil) + " " + err.Error()
	}
	return ""
}

func (a *App) statusVisible() bool {
	return a.status != "" && time.Since(a.born) < 6*time.Second
}

func (a *App) pickBusy() bool {
	for _, on := range a.pick {
		if on {
			return true
		}
	}
	return false
}

// meterLevel 是电平表读数：引擎给的块峰值按时间往下掉，
// 让停播后的指针平滑归零而不是跳零。
func (a *App) meterLevel() float64 {
	p := a.engine.Peak()
	if p > a.level {
		a.level = p
		return p
	}
	if a.playing() {
		return a.level
	}
	a.level *= 0.72
	if a.level < 0.001 {
		a.level = 0
	}
	return a.level
}

func ptr[T any](v T) *T { return &v }
