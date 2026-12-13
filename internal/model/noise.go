package model

import "math"

// 色噪声表：白/粉/棕一次生成、整表复用。
//
// 逐字节口径与 Web 版 src/model/noise.ts、Godot 版 mixer_noise.gd 对齐：
// 同一个 32 位线性同余序列、同一组 Kellet 系数、同样的"去趋势 + 峰值归一"，
// 且每一步中间量都存进 float32 再读回——否则三版对拍会红在最后一位。
const (
	NoiseTableSize = 65536
	noiseWarmup    = 8192
	noiseStride    = 4096

	noiseSeed  = uint32(2463575424)
	noiseMult  = uint32(1664525)
	noiseAdder = uint32(1013904223)
)

// NoiseStartAt 是第 index 路在表内的游标起点：间距 4096 保证 12 路互不重叠。
func NoiseStartAt(index int) int {
	i := (index * noiseStride) % NoiseTableSize
	if i < 0 {
		i += NoiseTableSize
	}
	return i
}

var noiseTables [3][]float32

// NoiseTable 取某种颜色的整表，算过的一直缓存。
func NoiseTable(w Wave) []float32 {
	i := noiseIndex(w)
	if i < 0 {
		return nil
	}
	if t := noiseTables[i]; t != nil {
		return t
	}
	t := buildNoise(w)
	noiseTables[i] = t
	return t
}

func noiseIndex(w Wave) int {
	switch w {
	case WaveWhite:
		return 0
	case WavePink:
		return 1
	case WaveBrown:
		return 2
	}
	return -1
}

// f32 只截"落表"那一步，对齐 TS 的 Float32Array 与 Godot 的 PackedFloat32Array。
// 滤波状态 b0..b6 两边都留双精度：把它们也逐个截位会让三版对拍红在小数点后第七位。
func f32(v float64) float64 { return float64(float32(v)) }

func buildNoise(color Wave) []float32 {
	t := make([]float32, NoiseTableSize)
	s := noiseSeed
	var b0, b1, b2, b3, b4, b5, b6, brown float64
	idx := 0

	for i := 0; i < NoiseTableSize+noiseWarmup; i++ {
		s = s*noiseMult + noiseAdder // uint32 天然绕回低 32 位
		w := f32(float64(s>>8)/8388608.0 - 1.0)
		v := w
		switch color {
		case WavePink:
			// Paul Kellet 的 refined pink：六条一极点加一条直通，最后乘 0.11 拉回单位幅度。
			b0 = b0*0.99886 + w*0.0555179
			b1 = b1*0.99332 + w*0.0750759
			b2 = b2*0.969 + w*0.153852
			b3 = b3*0.8665 + w*0.3104856
			b4 = b4*0.55 + w*0.5329522
			b5 = b5*-0.7616 - w*0.016898
			v = (b0 + b1 + b2 + b3 + b4 + b5 + b6 + w*0.5362) * 0.11
			b6 = w * 0.115926
		case WaveBrown:
			brown = (brown + w*0.02) / 1.02
			v = brown
		}
		if i >= noiseWarmup {
			t[idx] = float32(v)
			idx++
		}
	}

	// 去趋势：把首尾之差沿整张表线性抹平，表尾精确回到表头——
	// 棕噪声是随机游走，不抹掉这一步的话每绕一圈就是一个响指。
	drift := float64(t[NoiseTableSize-1]) - float64(t[0])
	for i := range t {
		t[i] = float32(f32(float64(t[i]) - drift*(float64(i)/float64(NoiseTableSize-1))))
	}

	peak := 0.0001
	for _, v := range t {
		peak = math.Max(peak, math.Abs(float64(v)))
	}
	for i := range t {
		t[i] = float32(f32(float64(t[i]) / peak))
	}
	return t
}
