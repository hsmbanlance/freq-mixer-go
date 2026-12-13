// Command genicon 画 resources/icon.png 与 icon-foreground.png：四路推子加一条正弦。
//
// 图标是代码画出来的，不引外部素材——这版整个工程都只在 MIT/Apache/BSD 这一侧
// 找依赖，图标若来自某个图标包，反而成了唯一需要单独交代许可的文件。
// 改样式改这里的参数重跑即可，产物是可复现的。
//
// 画两次：桌面图标是"底色 + 图案"的实心方图；安卓自适应图标把图案单独交出去
// （带透明），底色由 mygo.json 的 adaptiveIcon.background 提供，这样启动器套
// 圆形／方形／圆角蒙版时露出来的是同一块颜色而不是白边。
package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
)

const (
	size = 1024
	ss   = 4 // 超采样倍数：先画 4096，再盒式降采样回 1024 拿到平滑边缘
)

type rgb struct{ r, g, b float64 }

func hex(s string) rgb {
	v, _ := strconv.ParseUint(s, 16, 32)
	return rgb{float64(v>>16&0xFF) / 255, float64(v>>8&0xFF) / 255, float64(v&0xFF) / 255}
}

var (
	bg   = hex("0F1115")
	rail = hex("2A2F3A")
	// 正弦用青色，和第一路推子的蓝分开——同色会让人以为这条线属于某个通道。
	accent  = hex("5AD1E8")
	knobs   = []rgb{hex("4C8DF6"), hex("34C77B"), hex("E0A44C"), hex("D9605B")}
	knobPos = []float64{0.34, 0.62, 0.46, 0.74} // 每路推子停在哪（0 顶 1 底）
)

func main() {
	n := size * ss
	fg := image.NewNRGBA(image.Rect(0, 0, n, n)) // 透明底：只画图案

	// 图案整体收在中央 66% 里，保证被圆形或方形蒙版裁掉边缘也不丢内容。
	box := float64(n) * 0.66
	x0 := (float64(n) - box) / 2
	y0 := (float64(n) - box) / 2

	railW := n / 55
	knobW, knobH := n/20, n/24
	centers := make([]float64, len(knobs))
	for i := range centers {
		centers[i] = x0 + box*(2*float64(i)+1)/8
		// 推子轨道：一条圆头竖线。
		stampLine(fg, centers[i], y0, centers[i], y0+box, float64(railW), rail)
	}

	// 正弦画在轨道之上、推子帽之下：三层的前后关系一眼能读出来，
	// 而不是糊成一团——细一号是为此，不是为了省像素。
	amp := box * 0.13
	mid := y0 + box/2
	steps := n * 2
	for s := 0; s <= steps; s++ {
		t := float64(s) / float64(steps)
		x := x0 + t*box
		y := mid + amp*math.Sin(2*math.Pi*2*t-math.Pi/2)
		stampDisc(fg, x, y, float64(n/120), accent)
	}

	for i, cx := range centers {
		// 推子帽：横向圆角块，位置即该路当前电平。
		cy := y0 + box*knobPos[i]
		stampLine(fg, cx-float64(knobW)/2, cy, cx+float64(knobW)/2, cy, float64(knobH), knobs[i])
	}

	if err := os.MkdirAll("resources", 0o755); err != nil {
		panic(err)
	}
	write(filepath.Join("resources", "icon-foreground.png"), downsample(fg, size))
	write(filepath.Join("resources", "icon.png"), downsample(over(bg, fg), size))
}

// over 把透明图层合成到纯色底上，得到桌面用的实心方图。
func over(base rgb, src *image.NRGBA) *image.NRGBA {
	dst := image.NewNRGBA(src.Bounds())
	for y := src.Bounds().Min.Y; y < src.Bounds().Max.Y; y++ {
		for x := src.Bounds().Min.X; x < src.Bounds().Max.X; x++ {
			c := src.NRGBAAt(x, y)
			a := float64(c.A) / 255
			dst.SetNRGBA(x, y, color.NRGBA{
				uint8((float64(c.R)/255*a+base.r*(1-a))*255 + 0.5),
				uint8((float64(c.G)/255*a+base.g*(1-a))*255 + 0.5),
				uint8((float64(c.B)/255*a+base.b*(1-a))*255 + 0.5),
				255,
			})
		}
	}
	return dst
}

func write(path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}

func toNRGBA(c rgb) color.NRGBA {
	return color.NRGBA{uint8(c.r*255 + 0.5), uint8(c.g*255 + 0.5), uint8(c.b*255 + 0.5), 255}
}

// stampLine 沿 a→b 每步落一个圆盘，连出圆头线段。超采样下步长取半径的一半就够密。
func stampLine(img *image.NRGBA, x0, y0, x1, y1, w float64, c rgb) {
	dx, dy := x1-x0, y1-y0
	length := math.Hypot(dx, dy)
	step := math.Max(1, w/4)
	for d := 0.0; d <= length; d += step {
		t := d / math.Max(length, 1)
		stampDisc(img, x0+dx*t, y0+dy*t, w/2, c)
	}
}

func stampDisc(img *image.NRGBA, cx, cy, r float64, c rgb) {
	i0, i1 := int(cx-r), int(cx+r)
	j0, j1 := int(cy-r), int(cy+r)
	for j := j0; j <= j1; j++ {
		for i := i0; i <= i1; i++ {
			if i < 0 || j < 0 || i >= img.Bounds().Dx() || j >= img.Bounds().Dy() {
				continue
			}
			if math.Hypot(float64(i)-cx, float64(j)-cy) <= r {
				img.SetNRGBA(i, j, toNRGBA(c))
			}
		}
	}
}

// downsample 把超采样图按 ss×ss 盒式平均回目标尺寸，alpha 一起平均以保住透明边缘。
func downsample(src *image.NRGBA, out int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, out, out))
	n := uint32(ss * ss)
	for y := 0; y < out; y++ {
		for x := 0; x < out; x++ {
			var r, g, b, a uint32
			for dy := 0; dy < ss; dy++ {
				for dx := 0; dx < ss; dx++ {
					c := src.NRGBAAt(x*ss+dx, y*ss+dy)
					// 非预乘：只按覆盖到的像素取均值，否则透明黑会把边缘拉灰。
					if c.A == 0 {
						continue
					}
					r += uint32(c.R)
					g += uint32(c.G)
					b += uint32(c.B)
					a += uint32(c.A)
				}
			}
			if a == 0 {
				continue
			}
			k := a / 255
			if k == 0 {
				k = 1
			}
			dst.SetNRGBA(x, y, color.NRGBA{uint8(r / k), uint8(g / k), uint8(b / k), uint8(a / n)})
		}
	}
	return dst
}
