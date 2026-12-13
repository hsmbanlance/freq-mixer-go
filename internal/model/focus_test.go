package model

import "testing"

// fakeBridge 替原生侧记账：申请与释放各发出几次，一眼能读出来，
// 而不是散在闭包里的裸数字。
type fakeBridge struct {
	requests int
	abandons int
}

func (b *fakeBridge) Request() { b.requests++ }
func (b *fakeBridge) Abandon() { b.abandons++ }

// probe 记策略打出去的两个副作用。
type probe struct {
	silenced int
	changed  int
}

func focusWith(bridge FocusBridge) (*Focus, *probe) {
	f := &Focus{}
	p := &probe{}
	if bridge != nil {
		f.bridge = bridge
	}
	f.OnSilence = func() { p.silenced++ }
	f.OnStateChanged = func() { p.changed++ }
	return f, p
}

// TestAudioFocus 与 Web 版 selftest 的 testAudioFocus、Godot 版
// tests/test_mixer.gd 的 _test_audio_focus 逐条对得上：同一台状态机，
// 三版各自的测试跑同样的断言。
func TestAudioFocus(t *testing.T) {
	// 桌面口径：桥是 nil，状态机照跑，但一个外呼都不该有。
	t.Run("no bridge", func(t *testing.T) {
		f, p := focusWith(nil)
		f.SetWantSound(true)
		if f.Holding || f.LastRequest != "skipped" {
			t.Fatalf("桌面上没有桥应只记状态: holding=%v last=%q", f.Holding, f.LastRequest)
		}
		if f.OutputScale() != 1 || f.NoticeKey() != "" {
			t.Fatalf("桌面上的比例与提示都该是空: %v %q", f.OutputScale(), f.NoticeKey())
		}
		f.Release()
		if p.changed != 2 {
			t.Fatalf("跳过与收尾各报一次状态，changed=%d", p.changed)
		}
	})

	// 起播申请：边沿上只发一次，结果异步落回才算持有。
	t.Run("request edge", func(t *testing.T) {
		b := &fakeBridge{}
		f, p := focusWith(b)
		f.SetWantSound(true)
		if b.requests != 1 || f.Holding {
			t.Fatalf("结果没回来之前不该算持有: req=%d holding=%v", b.requests, f.Holding)
		}
		f.OnRequestResult(true)
		if !f.Holding || f.LastRequest != "granted" {
			t.Fatalf("granted 才落下持有: %v %q", f.Holding, f.LastRequest)
		}
		if p.changed != 1 {
			t.Fatalf("申请结果落回时报一次状态，changed=%d", p.changed)
		}
		f.SetWantSound(true)
		if b.requests != 1 {
			t.Fatalf("同一档重复想出声不该再申请，req=%d", b.requests)
		}
		f.SetWantSound(false)
		if b.abandons != 1 || f.Holding {
			t.Fatalf("全部静音应立刻释放: ab=%d holding=%v", b.abandons, f.Holding)
		}
		f.SetWantSound(false)
		if b.abandons != 1 {
			t.Fatalf("重复的全静不该再释放，ab=%d", b.abandons)
		}
		f.OnRequestResult(true)
		if f.Holding {
			t.Fatal("释放之后迟到的结果不该被认")
		}
	})

	// LOSS：摘监听 + 停声 + 提示，而且不能自己又把焦点要回来。
	t.Run("loss", func(t *testing.T) {
		b := &fakeBridge{}
		f, p := focusWith(b)
		f.SetWantSound(true)
		f.OnRequestResult(true)
		f.OnFocusChange(FocusLoss)
		if p.silenced != 1 {
			t.Fatalf("LOSS 应停声一次，silenced=%d", p.silenced)
		}
		if f.WantSound || f.Holding || b.abandons != 1 {
			t.Fatalf("LOSS 之后不再持有、也没留着想出声的旗: want=%v hold=%v ab=%d", f.WantSound, f.Holding, b.abandons)
		}
		if f.NoticeKey() != "focus.loss" {
			t.Fatalf("LOSS 说的是被拿走，key=%q", f.NoticeKey())
		}
		f.SetWantSound(false)
		if b.abandons != 1 {
			t.Fatalf("停声后同步下来的 false 不算新边沿，ab=%d", b.abandons)
		}
	})

	t.Run("transient", func(t *testing.T) {
		b := &fakeBridge{}
		f, p := focusWith(b)
		f.SetWantSound(true)
		f.OnRequestResult(true)
		f.OnFocusChange(FocusTransient)
		if p.silenced != 1 || f.NoticeKey() != "focus.transient" {
			t.Fatalf("临时失焦也停声、提示另说一句: silenced=%d key=%q", p.silenced, f.NoticeKey())
		}
	})

	// DUCK：不停声，只把比例压到 25%。
	t.Run("duck", func(t *testing.T) {
		b := &fakeBridge{}
		f, p := focusWith(b)
		f.SetWantSound(true)
		f.OnRequestResult(true)
		f.OnFocusChange(FocusDuck)
		if p.silenced != 0 {
			t.Fatalf("能让道就不该停声，silenced=%d", p.silenced)
		}
		if !f.Ducked || f.OutputScale() != FocusDuckScale {
			t.Fatalf("DUCK 应把输出压到 25%%，scale=%v", f.OutputScale())
		}
		if !f.WantSound || !f.Holding {
			t.Fatal("让道期间仍然想出声、仍然持有焦点")
		}
		if f.NoticeKey() != "focus.duck" {
			t.Fatalf("让道要说一句，key=%q", f.NoticeKey())
		}
		if p.changed != 2 {
			t.Fatalf("让道也走一次状态上报，changed=%d", p.changed)
		}
		f.OnFocusChange(FocusGain)
		if f.Ducked || f.OutputScale() != 1 {
			t.Fatalf("拿回焦点后比例该还原，scale=%v", f.OutputScale())
		}
		if f.NoticeKey() != "focus.restored" {
			t.Fatalf("恢复也要说一句，key=%q", f.NoticeKey())
		}
		// duck 期间全静：释放要把比例一起收回，否则总线会一直停在 -12 dB。
		f.OnFocusChange(FocusDuck)
		f.SetWantSound(false)
		if f.OutputScale() != 1 || f.Ducked {
			t.Fatalf("让道中途全静，比例跟着还原: scale=%v ducked=%v", f.OutputScale(), f.Ducked)
		}
	})

	// 申请被拒：不停声、不持焦点，后面也不该去 abandon 一条没挂上的监听。
	t.Run("denied", func(t *testing.T) {
		b := &fakeBridge{}
		f, p := focusWith(b)
		f.SetWantSound(true)
		f.OnRequestResult(false)
		if f.Holding || f.LastRequest != "denied" {
			t.Fatalf("被拒不报错也不停声: hold=%v last=%q", f.Holding, f.LastRequest)
		}
		if p.silenced != 0 {
			t.Fatal("拿不到焦点照样能出声（礼貌不是门）")
		}
		f.SetWantSound(false)
		if b.abandons != 0 {
			t.Fatalf("没持过就不该注销，ab=%d", b.abandons)
		}
		f.Release()
		if b.abandons != 1 {
			t.Fatalf("release 应无条件摘一次监听，ab=%d", b.abandons)
		}
	})

	// 申请还在途就全静：abandon 照发，迟到的结果不认。
	t.Run("pending release", func(t *testing.T) {
		b := &fakeBridge{}
		f, _ := focusWith(b)
		f.SetWantSound(true)
		f.SetWantSound(false)
		if b.requests != 1 || b.abandons != 1 {
			t.Fatalf("在途的申请遇到全静，释放不会漏: req=%d ab=%d", b.requests, b.abandons)
		}
		f.OnRequestResult(true)
		if f.Holding || f.LastRequest != "released" {
			t.Fatalf("在途释放之后回来的结果只当没看见: hold=%v last=%q", f.Holding, f.LastRequest)
		}
	})

	// 桥晚到（原生插件是异步装载的）：已经想出声的话，换上桥要当场补一次申请。
	t.Run("late bridge", func(t *testing.T) {
		b := &fakeBridge{}
		f, _ := focusWith(nil)
		f.SetWantSound(true)
		if f.LastRequest != "skipped" {
			t.Fatalf("桥没到之前先记一次跳过，last=%q", f.LastRequest)
		}
		f.SetBridge(b)
		if b.requests != 1 {
			t.Fatalf("桥晚到时按当前 WantSound 补一次申请，req=%d", b.requests)
		}
		f.OnRequestResult(true)
		if !f.Holding {
			t.Fatal("补的那次申请同样该能落回持有")
		}
		f.SetBridge(nil)
		f.SetWantSound(false)
		if b.abandons != 0 {
			t.Fatalf("桥拆了之后不再对外注销（外面那层自己收尾），ab=%d", b.abandons)
		}
	})

	// 系统给了个没见过的码：只记一句提示，绝不停声也不改比例。
	t.Run("unknown kind", func(t *testing.T) {
		b := &fakeBridge{}
		f, p := focusWith(b)
		f.SetWantSound(true)
		f.OnRequestResult(true)
		f.OnFocusChange("whatever")
		if p.silenced != 0 || f.OutputScale() != 1 || !f.Holding {
			t.Fatalf("认不出的码什么都不动: silenced=%d scale=%v hold=%v", p.silenced, f.OutputScale(), f.Holding)
		}
		if f.NoticeKey() != "focus.unknown" {
			t.Fatalf("认不出的码只留一句提示，key=%q", f.NoticeKey())
		}
	})

	// 与原生侧的串名契约：Kotlin/Java 把系统的 int 归一化成这四个小写串，两边一字不差。
	if got := FocusGain + "," + FocusLoss + "," + FocusTransient + "," + FocusDuck; got != "gain,loss,transient,duck" {
		t.Fatalf("四种变化的串须与原生侧对齐: %q", got)
	}
	if FocusDuckScale != 0.25 {
		t.Fatalf("让道比例三版同为 25%%: %v", FocusDuckScale)
	}

	// 策略可能说出口的五句提示，逐档都得有译文（键名写错的话这里红，界面上则是一片空白）。
	for _, key := range []string{"focus.loss", "focus.transient", "focus.duck", "focus.restored", "focus.unknown"} {
		for _, code := range Locales {
			if TAt(code, key) == "" {
				t.Errorf("%s 在 %s 没有译文", key, code)
			}
		}
	}
}
