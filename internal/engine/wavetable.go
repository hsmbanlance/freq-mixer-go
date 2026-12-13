package engine

import (
	"math"

	"github.com/qoder/freqmixer/internal/model"
)

// 带宽受限波表：与 Web 版 src/cli/render.ts 的 tableFor 逐条同构。
// 缓存键是"波型:谐波上限"而不是"波型:频率"——同一谐波数下算出来的表完全相同，
// 按键缓存能让 12 路滑频也只占几张表。

const tableCacheLimit = 96

var tables = map[string][]float32{}

func waveTable(wave model.Wave, freq, sampleRate float64) []float32 {
	maxHarm := math.Floor(sampleRate * 0.45 / math.Max(freq, 1))
	if maxHarm > float64(model.TableSize/8) {
		maxHarm = float64(model.TableSize / 8)
	}
	if maxHarm < 1 {
		maxHarm = 1
	}
	key := string(wave) + ":" + itoa(int(maxHarm))
	if t, ok := tables[key]; ok {
		return t
	}

	t := make([]float32, model.TableSize)
	peak := 0.0001
	for i := range t {
		x := 2 * math.Pi * float64(i) / float64(model.TableSize)
		var s float64
		switch wave {
		case model.WaveSine:
			s = math.Sin(x)
		case model.WaveSquare:
			for h := 1.0; h <= maxHarm; h += 2 {
				s += math.Sin(h*x) / h
			}
		case model.WaveSawtooth:
			for h := 1.0; h <= maxHarm; h += 1 {
				if math.Mod(h, 2) == 1 {
					s += math.Sin(h*x) / h
				} else {
					s -= math.Sin(h*x) / h
				}
			}
			s *= -1
		default: // triangle
			sign := 1.0
			for h := 1.0; h <= maxHarm; h += 2 {
				s += sign * math.Sin(h*x) / (h * h)
				sign = -sign
			}
		}
		t[i] = float32(s)
		if a := math.Abs(s); a > peak {
			peak = a
		}
	}
	for i := range t {
		t[i] = float32(float64(t[i]) / peak)
	}

	if len(tables) > tableCacheLimit {
		tables = map[string][]float32{}
	}
	tables[key] = t
	return t
}

// readTable 按 0..1 的相位线性插值读数，表尾绕回表头。
func readTable(tab []float32, phase float64) float64 {
	idx := phase * model.TableSize
	i0 := int(math.Trunc(idx)) & (model.TableSize - 1)
	frac := idx - float64(i0)
	return float64(tab[i0])*(1-frac) + float64(tab[(i0+1)&(model.TableSize-1)])*frac
}
