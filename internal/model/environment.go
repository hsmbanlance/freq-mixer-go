package model

import "math"

// 环境仿真预设：混音之后的一整套空间参数。与 Web 版 environments.ts、
// Godot 版 mixer_environment.gd 是同一份语义表（数值逐条对齐）。
//
//	Rt60        混响尾巴衰减 60 dB 的时间（秒），决定"空间多大"
//	PreDelayMs  直达声与混响之间的间隔
//	HzHp/HzLp   高通/低通截止：低频浑浊与高频空气吸收
//	Wet         满强度时湿信号的比例
//	Taps        离散回声（延迟 ms / 相对直达声的电平 dB / 声像 -1~1）
type Tap struct {
	Ms  float64
	DB  float64
	Pan float64
}

type EnvSpec struct {
	Key        string
	Label      string
	Hint       string
	Rt60       float64
	PreDelayMs float64
	HpHz       float64
	LpHz       float64
	Wet        float64
	Taps       []Tap
}

const (
	EnvFreqMin   = 20.0
	EnvFreqMax   = 20500.0
	IrMinSeconds = 0.1
	IrMaxSeconds = 4.0
	TapMaxMs     = 1500.0
	TapMinDB     = -60.0
	roomTau      = 0.55
)

// Environments 的顺序即下拉与 CLI 的序号，别再往中间插。
var Environments = []EnvSpec{
	{Key: "bypass", Label: "无（直出）", Hint: "不加任何空间处理，混音结果直接输出",
		HpHz: 20, LpHz: EnvFreqMax}, // 滤波器参数照抄 Web 版，反正 wet=0 时不参与
	{Key: "car", Label: "汽车车厢", Hint: "极短、强吸收：内饰吃掉高频，声音贴脸",
		Rt60: 0.10, PreDelayMs: 3, HpHz: 180, LpHz: 3000, Wet: 0.30,
		Taps: []Tap{{Ms: 12, DB: -16, Pan: 0}}},
	{Key: "living", Label: "客厅卧室", Hint: "家具吸音的居家小房间，尾巴短而不亮",
		Rt60: 0.22, PreDelayMs: 5, HpHz: 90, LpHz: 5200, Wet: 0.20,
		Taps: []Tap{{Ms: 24, DB: -14, Pan: 0}}},
	{Key: "bathroom", Label: "小浴室", Hint: "瓷砖硬反射：亮、短，带明显颤动回声",
		Rt60: 0.35, PreDelayMs: 8, HpHz: 150, LpHz: 9500, Wet: 0.34,
		Taps: []Tap{{Ms: 18, DB: -6, Pan: 0.1}, {Ms: 34, DB: -9, Pan: -0.1}}},
	{Key: "stairwell", Label: "楼梯间", Hint: "狭长混凝土竖井，反射密集且偏高",
		Rt60: 0.65, PreDelayMs: 15, HpHz: 200, LpHz: 7000, Wet: 0.42,
		Taps: []Tap{{Ms: 40, DB: -8, Pan: 0.3}, {Ms: 85, DB: -13, Pan: -0.3}}},
	{Key: "cellar", Label: "地下室", Hint: "低而闷：低频堆积、高频几乎全被吸收",
		Rt60: 1.30, PreDelayMs: 18, HpHz: 70, LpHz: 2600, Wet: 0.44,
		Taps: []Tap{{Ms: 45, DB: -9, Pan: 0}, {Ms: 100, DB: -14, Pan: 0}}},
	{Key: "factory", Label: "混凝土厂房", Hint: "大空间低频轰鸣，尾巴长且脏",
		Rt60: 1.20, PreDelayMs: 20, HpHz: 55, LpHz: 5000, Wet: 0.45,
		Taps: []Tap{{Ms: 65, DB: -7, Pan: 0.4}, {Ms: 140, DB: -12, Pan: -0.3}}},
	{Key: "hall", Label: "音乐厅大厅", Hint: "均匀的厅堂混响，预延迟让直达声保持清晰",
		Rt60: 1.70, PreDelayMs: 30, HpHz: 60, LpHz: 8500, Wet: 0.44,
		Taps: []Tap{{Ms: 55, DB: -9, Pan: 0.5}, {Ms: 110, DB: -14, Pan: -0.5}}},
	{Key: "church", Label: "教堂", Hint: "3 秒以上的长尾，高频保留得多，空间感最夸张",
		Rt60: 3.40, PreDelayMs: 55, HpHz: 45, LpHz: 11000, Wet: 0.50,
		Taps: []Tap{{Ms: 90, DB: -10, Pan: 0.6}, {Ms: 210, DB: -15, Pan: -0.6}}},
	{Key: "tunnel", Label: "隧道", Hint: "又长又闷，回声沿管轴方向反复",
		Rt60: 2.20, PreDelayMs: 25, HpHz: 110, LpHz: 3800, Wet: 0.50,
		Taps: []Tap{{Ms: 70, DB: -6, Pan: 0.2}, {Ms: 160, DB: -10, Pan: -0.2}}},
	{Key: "valley", Label: "山谷", Hint: "两声明显的分立回声（约 0.32 s / 0.68 s）+ 明亮短尾",
		Rt60: 0.90, PreDelayMs: 120, HpHz: 120, LpHz: 12500, Wet: 0.38,
		Taps: []Tap{{Ms: 320, DB: -4, Pan: 0.6}, {Ms: 680, DB: -10, Pan: -0.5}}},
}

// EnvAt 越界回到直出。
func EnvAt(index int) EnvSpec {
	if index < 0 || index >= len(Environments) {
		return Environments[0]
	}
	return Environments[index]
}

// EnvIndexOf 按 key 找档位：会话里存的是 key，改名或调顺序都不会让旧会话错位。
func EnvIndexOf(key string) int {
	for i, e := range Environments {
		if e.Key == key {
			return i
		}
	}
	return 0
}

func ClampHz(hz float64) float64 { return Clamp(hz, EnvFreqMin, EnvFreqMax) }

// RoomSizeFor 把直觉的 RT60 秒数换算成混响衰减旋钮（0.1s→0.15，1.7s→0.76，3.4s→0.86）。
func RoomSizeFor(rt60 float64) float64 {
	if rt60 <= 0 {
		return 0
	}
	return Clamp(rt60/(rt60+roomTau), 0.02, 0.97)
}

// IrSeconds 是 IR 长度：尾巴 + 预延迟，向上取整到 0.1 秒，夹在上下限之间。
func IrSeconds(spec EnvSpec) float64 {
	raw := math.Ceil((spec.Rt60+spec.PreDelayMs/1000)*10) / 10
	return Clamp(raw, IrMinSeconds, IrMaxSeconds)
}

// WetLevel 是强度 0~1 时湿信号的最终比例；直出档永远是 0。
func WetLevel(spec EnvSpec, amount float64) float64 {
	if spec.Key == "bypass" {
		return 0
	}
	return Clamp(spec.Wet*Clamp(amount, 0, 1), 0, 1)
}

// TapLevelDB 把强度往无声方向推（线性域相乘，再回到 dB）。
func TapLevelDB(baseDB, amount float64) float64 {
	a := Clamp(amount, 0, 1)
	if a <= 0 {
		return TapMinDB
	}
	db := baseDB + 20*math.Log10(a)
	return Clamp(db, TapMinDB, 0)
}
