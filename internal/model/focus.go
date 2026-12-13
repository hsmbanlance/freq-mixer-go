package model

// FocusDuckScale 是"别人只要一小会儿"时主输出的比例。不停声，只让路——
// 导航播报、来电内线这类短暂占用，用户听到的是变轻而不是断掉。
const FocusDuckScale = 0.25

// 原生桥回传的四种焦点变化，取值与 Web 版 FOCUS_* 、Godot 版 MixerFocusPolicy 逐字对齐：
// 三版共用同一套词表键，也共用同一套回传串，对拍时不需要再映射一次。
const (
	FocusGain      = "gain"
	FocusLoss      = "loss"
	FocusTransient = "transient"
	FocusDuck      = "duck"
)

// FocusBridge 是外呼层：Request 只负责把申请发出去，结果异步送回 OnRequestResult
// （JNI 调用没有同步返回这一说）；Abandon 立刻发出即可，原生侧按投递顺序排在申请之后。
// 传 nil 表示没有桥——桌面上就是这种情形。
type FocusBridge interface {
	Request()
	Abandon()
}

// Focus 是安卓音频焦点的策略层：纯状态机，一个平台符号都不碰，
// 所以能在桌面的 go test 里把整台机器跑满，不需要真机。
//
// 口径（桥为 nil 时退化成"只记状态、不外呼"，行为与没加这层之前逐位相同）：
//   - 起播申请 AUDIOFOCUS_GAIN，全部静音立刻释放；申请与释放都只看 WantSound 的
//     边沿，同一档重复"想出声"不会再请求一次。
//   - Loss / Transient：焦点被别人彻底或临时拿走 ⇒ 摘掉监听、停声（OnSilence），
//     并把 WantSound 归位 false——否则停声之后同步下来的"已经没声音了"
//     会被当成一次新的边沿，当场把焦点又要回去。
//   - Duck：不停声，只把输出比例压到 FocusDuckScale，焦点回来时还原。
//   - 这一层不改 Mixer 的 master（那是用户存进会话里的偏好），只报 OutputScale，
//     比例落在真正出声的那一层。
//   - 申请结果是异步回来的，所以在途标记 pending 上做了两件事：迟到的结果一律不认
//     （边沿已经换过），释放时在途的申请照样摘一次，免得焦点悬在半空没人还。
//   - NoticeKey 给的是词表键，界面自己翻译；LastRequest 只进日志与单测，不进词表。
type Focus struct {
	bridge FocusBridge
	// OnSilence 与 OnStateChanged 由接线处注入：停声、对外可见的状态变了。
	OnSilence      func()
	OnStateChanged func()

	WantSound bool
	Holding   bool
	Ducked    bool
	Reason    string
	// LastRequest 是最近一次申请的事实："granted"/"denied"/"skipped"/"released"。
	LastRequest string
	pending     bool
}

// SetBridge 换上原生桥。桥什么时候到都行（原生侧是异步装载的）：
// 换上之后若界面早就想出声，这里补一次边沿。
func (f *Focus) SetBridge(b FocusBridge) {
	f.bridge = b
	if b != nil && f.WantSound && !f.Holding {
		f.requestSound()
	}
}

// SetWantSound 是界面/模型的"现在想不想出声"，边沿触发申请与释放。
func (f *Focus) SetWantSound(next bool) {
	if next == f.WantSound {
		return
	}
	f.WantSound = next
	if next {
		f.requestSound()
	} else {
		f.releaseFocus()
	}
}

// OnFocusChange 是焦点变化的唯一入口：桥的回调与单测都走这里。
func (f *Focus) OnFocusChange(kind string) {
	switch kind {
	case FocusLoss, FocusTransient:
		f.releaseFocus()
		f.WantSound = false
		if kind == FocusLoss {
			f.Reason = "focus.loss"
		} else {
			f.Reason = "focus.transient"
		}
		f.silence()
	case FocusDuck:
		f.Ducked = true
		f.Reason = "focus.duck"
	case FocusGain:
		f.Holding = true
		f.Ducked = false
		f.Reason = "focus.restored"
	default:
		f.Reason = "focus.unknown"
	}
	f.changed()
}

// OnRequestResult 是原生申请结果回来时唯一的落点。在途标记已经清掉
// （换过边沿或已释放）就不认这次结果。
func (f *Focus) OnRequestResult(granted bool) {
	if !f.pending {
		return
	}
	f.pending = false
	if granted {
		f.LastRequest = "granted"
		f.Holding = true
		f.Ducked = false
		f.Reason = ""
	} else {
		f.LastRequest = "denied"
	}
	f.changed()
}

// Release 是退出/关窗用的公开口：不管手里有没有焦点都摘一次，
// 免得原生侧留着一个没人接的监听。
func (f *Focus) Release() {
	f.WantSound = false
	if f.bridge != nil {
		f.bridge.Abandon()
	}
	f.releaseFocus()
	f.changed()
}

// OutputScale 是接线处唯一要读的数。
func (f *Focus) OutputScale() float64 {
	if f.Ducked {
		return FocusDuckScale
	}
	return 1
}

// NoticeKey 是状态栏要说的那句的词表键，"" 表示没什么可说。
func (f *Focus) NoticeKey() string { return f.Reason }

// requestSound 申请一次焦点。桥不在（桌面）或系统拒绝都不抛也不停声——
// 焦点是对外加的礼貌，不是能不能出声的门。
func (f *Focus) requestSound() {
	if f.bridge == nil {
		f.LastRequest = "skipped"
		f.changed()
		return
	}
	f.pending = true
	f.bridge.Request()
}

func (f *Focus) releaseFocus() {
	if f.bridge != nil && (f.Holding || f.pending) {
		f.bridge.Abandon()
	}
	f.pending = false
	f.Holding = false
	f.Ducked = false
	f.Reason = ""
	f.LastRequest = "released"
}

func (f *Focus) silence() {
	if f.OnSilence != nil {
		f.OnSilence()
	}
}

func (f *Focus) changed() {
	if f.OnStateChanged != nil {
		f.OnStateChanged()
	}
}
