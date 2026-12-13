package main

import (
	"testing"

	"github.com/qoder/freqmixer/internal/engine"
	"github.com/qoder/freqmixer/internal/model"
)

// TestFocusWiring 盯的是接线层那两条边：策略的结论有没有落到引擎的输出比例上，
// 停声有没有落到模型上。状态机本身在 internal/model/focus_test.go 里跑满，这里不重跑。
func TestFocusWiring(t *testing.T) {
	a := New()
	defer a.unsub()
	a.mixer.Add(model.Patch{Name: ptr("x"), On: ptr(true)})

	// 桌面上没有原生桥：想出声也只是记一笔"跳过"，输出比例纹丝不动。
	a.focus.SetWantSound(true)
	if a.focus.LastRequest != "skipped" {
		t.Fatalf("没桥就该记跳过，拿到 %q", a.focus.LastRequest)
	}
	if got := a.engine.FocusScale(); got != 1 {
		t.Fatalf("没拿到焦点也不该压输出，比例=%v", got)
	}

	// 让道：策略说 25%，引擎就得真的按 25% 出声。
	a.focus.OnFocusChange(model.FocusDuck)
	if got := a.engine.FocusScale(); got != model.FocusDuckScale {
		t.Fatalf("让道比例没贴到输出层，拿到 %v", got)
	}
	if a.focus.NoticeKey() != "focus.duck" {
		t.Fatalf("让道该有一句可说，key=%q", a.focus.NoticeKey())
	}
	if a.mixer.ActiveCount() == 0 {
		t.Fatal("让道期间不该顺手把通道关了")
	}
	a.focus.OnFocusChange(model.FocusGain)
	if got := a.engine.FocusScale(); got != 1 {
		t.Fatalf("拿回焦点后没还原，比例=%v", got)
	}

	// 被彻底拿走：振荡器全停，且停声同步回来的 false 不会被当成新边沿又要一次焦点。
	a.focus.OnFocusChange(model.FocusLoss)
	if n := a.mixer.ActiveCount(); n != 0 {
		t.Fatalf("LOSS 该把振荡器全关掉，还剩 %d 路", n)
	}
	if a.focus.NoticeKey() != "focus.loss" {
		t.Fatalf("被拿走要说一句，key=%q", a.focus.NoticeKey())
	}
	a.syncFocus()
	if a.focus.WantSound || a.focus.Holding || a.focus.LastRequest != "released" {
		t.Fatalf("LOSS 之后就该安静地待着: want=%v hold=%v last=%q",
			a.focus.WantSound, a.focus.Holding, a.focus.LastRequest)
	}
}

// TestSyncFocusWaitsForThePlayer 钉住 Go 版相对 Web 版收紧的那一格：
// 播放器没在拉流之前，"通道都开着"不足以构成想出声。
// 网页里 AudioContext 一直在跑，这儿没有——没按播放就申请焦点是失礼。
func TestSyncFocusWaitsForThePlayer(t *testing.T) {
	a := New()
	defer a.unsub()
	a.mixer.Add(model.Patch{Name: ptr("x"), On: ptr(true)})
	if a.mixer.ActiveCount() == 0 {
		t.Fatal("前提：这一路该是开着的")
	}
	a.syncFocus()
	if a.focus.WantSound {
		t.Fatal("播放器还没建，不该就已经想出声")
	}
	if a.focus.LastRequest != "" {
		t.Fatalf("一次申请都不该发出去，last=%q", a.focus.LastRequest)
	}
}

// TestFooterSaysWhyNotJustWhat 确认页脚那两句解释性文案压得住常规状态：
// 只写"48 kHz 运行中"在这种机器上是句假话——让道时用户听到的是变小，没设备时干脆没声。
func TestFooterSaysWhyNotJustWhat(t *testing.T) {
	a := New()
	defer a.unsub()
	if got := a.footerLine(); got == "" {
		t.Fatal("静止时的页脚也该有句话")
	}
	a.focus.OnFocusChange(model.FocusDuck)
	if got, want := a.footerLine(), model.T("focus.duck", nil); got != want {
		t.Fatalf("让道时页脚说的是让道:\n got %q\nwant %q", got, want)
	}
	a.note(model.T("focus.loss", nil))
	if got := a.footerLine(); got != a.status {
		t.Fatalf("刚发生的动作优先于焦点说明，拿到 %q", got)
	}
}

// TestEngineDefaultsToFullScale 让引擎的默认值也被钉住：
// 忘了 Store(1) 的话首屏就自带 -12 dB，而那在耳朵里跟"这软件声音好小"没区别。
func TestEngineDefaultsToFullScale(t *testing.T) {
	if got := engine.New().FocusScale(); got != 1 {
		t.Fatalf("新引擎的让路比例应为 1，拿到 %v", got)
	}
	e := engine.New()
	e.SetFocusScale(0)
	if got := e.FocusScale(); got != 1 {
		t.Fatalf("归零该回落到 1，拿到 %v", got)
	}
}
