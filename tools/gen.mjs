// 从 Web 版（规范口径）机械生成 Go 侧的预设表与十二档词表，
// 顺带落一份 testdata/web-constants.json 给"三版对齐"断言用。
//
// 用法：node tools/gen.mjs
// 之所以生成而不是手抄：数值与文案一旦漂了，跨版会话与对拍基线就会静默错位。
import { writeFileSync, mkdirSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { register } from "node:module";
import { resolve, dirname } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

register("./ts-resolve.mjs", { parentURL: import.meta.url });

const here = dirname(fileURLToPath(import.meta.url));
const goRoot = resolve(here, "..");
const webRoot = resolve(goRoot, "..", "freq-mixer");

// Windows 下绝对路径要走 file:// 才能被 ESM loader 收下。
const load = (rel) => import(pathToFileURL(resolve(webRoot, rel)).href);

const presets = await load("src/model/presets.ts");
const locale = await load("src/model/locale.ts");
const envs = await load("src/model/environments.ts");
const channel = await load("src/model/channel.ts");
const noise = await load("src/model/noise.ts");
const modulation = await load("src/model/modulation.ts");
const number = await load("src/model/number.ts");
const render = await load("src/cli/render.ts");
const mixerModel = await load("src/model/mixer-model.ts");

const gq = (s) => JSON.stringify(String(s)).replace(/[\ue000-\uf8ff]/g, (c) => `\\u${c.charCodeAt(0).toString(16).padStart(4, "0")}`);

// ---------------------------------------------------------------- presets
const pc = (c) =>
  `{Name: ${gq(c.name)}, Freq: ${c.freq}, Gain: ${c.gain}, Pan: ${c.pan}, ` +
  `Phase: ${c.phase ?? 0}, Wave: ${gq(c.wave)}, On: ${c.on}, ` +
  `LFO: ${c.lfo ?? 0}, Depth: ${c.lfoDepth ?? 0}, Target: ${gq(c.lfoTarget ?? "amp")}, ` +
  `Attack: ${c.attack ?? 0}, Decay: ${c.decay ?? 0}, Sustain: ${c.sustain ?? 1}, Release: ${c.release ?? 0}},`;

const presetSrc = [
  `package model`,
  ``,
  `// 由 tools/gen.mjs 从 Web 版 src/model/presets.ts 生成，别手改：`,
  `// 数值漂一个字节，跨版对拍与旧会话就会静默错位。`,
  ``,
  `type PresetChannel struct {`,
  `\tName    string`,
  `\tFreq    float64`,
  `\tGain    float64`,
  `\tPan     float64`,
  `\tPhase   float64`,
  `\tWave    Wave`,
  `\tOn      bool`,
  `\tLFO     float64`,
  `\tDepth   float64`,
  `\tTarget  Target`,
  `\tAttack  float64`,
  `\tDecay   float64`,
  `\tSustain float64`,
  `\tRelease float64`,
  `}`,
  ``,
  `// Patch 把预设摊成模型认得的补丁；省略的调制项在生成期就已填成默认值。`,
  `func (p PresetChannel) Patch() Patch {`,
  `\tf := func(v float64) *float64 { return &v }`,
  `\tb := func(v bool) *bool { return &v }`,
  `\ts := func(v string) *string { return &v }`,
  `\tw := func(v Wave) *Wave { return &v }`,
  `\tt := func(v Target) *Target { return &v }`,
  `\treturn Patch{Name: s(p.Name), Freq: f(p.Freq), Gain: f(p.Gain), Pan: f(p.Pan),`,
  `\t\tPhase: f(p.Phase), Wave: w(p.Wave), On: b(p.On), Mute: b(false),`,
  `\t\tLFO: f(p.LFO), Depth: f(p.Depth), Target: t(p.Target),`,
  `\t\tAttack: f(p.Attack), Decay: f(p.Decay), Sustain: f(p.Sustain), Release: f(p.Release)}`,
  `}`,
  ``,
  `type Preset struct {`,
  `\tID       string`,
  `\tLabel    string`,
  `\tHint     string`,
  `\tChannels []PresetChannel`,
  `}`,
  ``,
  `// Presets 的顺序即下拉与 CLI 的序号。Label/Hint 是规范中文口径（会话与旧命令认它），`,
  `// 界面文案走 t("preset.<id>.label")，两边由 parity 测试钉住。`,
  `var Presets = []Preset{`,
  ...presets.PRESETS.map(
    (p) =>
      `\t{ID: ${gq(p.id)}, Label: ${gq(p.label)}, Hint: ${gq(p.hint)}, Channels: []PresetChannel{` +
      (p.channels.length ? "\n" + p.channels.map((c) => `\t\t${pc(c)}`).join("\n") + "\n\t}},\n" : "}},\n")
  ),
  `}`,
  ``,
  `func FindPreset(id string) *Preset {`,
  `\tfor i := range Presets {`,
  `\t\tif Presets[i].ID == id {`,
  `\t\t\treturn &Presets[i]`,
  `\t\t}`,
  `\t}`,
  `\treturn nil`,
  `}`,
  ``,
].join("\n");

mkdirSync(resolve(goRoot, "internal/model"), { recursive: true });
writeFileSync(resolve(goRoot, "internal/model/presets_gen.go"), presetSrc, "utf8");

// ---------------------------------------------------------------- locales
const codes = locale.LOCALES;
const variants = [];
for (const key of locale.PLURAL_KEYS) {
  for (const code of codes) {
    for (const cat of locale.PLURAL_FORMS[code] ?? []) variants.push(`${key}#${cat}`);
  }
}
const allKeys = [...new Set([...locale.LOCALE_KEYS, ...variants])].sort();

const dictLines = [];
for (const code of codes) {
  const entries = allKeys
    .map((k) => [k, locale.tAt(code, k)])
    .filter(([, v]) => v !== "");
  dictLines.push(`\t${gq(code)}: {`);
  for (const [k, v] of entries) dictLines.push(`\t\t${gq(k)}: ${gq(v)},`);
  dictLines.push("\t},");
}

const localeSrc = [
  `package model`,
  ``,
  `// 由 tools/gen.mjs 从 Web 版 src/model/locale.ts 生成，别手改。`,
  `// 十二档基键完全相同，复数变体只存在于需要变格的语言——取不到就退回基键。`,
  ``,
  `// Locales 是固定的十二档顺序。`,
  `var Locales = []string{${codes.map(gq).join(", ")}}`,
  ``,
  `// LocaleNames 是语言自称名：下拉里无论当前是什么语言都显示该语言自己的写法。`,
  `var LocaleNames = map[string]string{`,
  ...codes.map((c) => `\t${gq(c)}: ${gq(locale.LOCALE_NAMES[c])},`),
  `}`,
  ``,
  `var localeStrings = map[string]map[string]string{`,
  ...dictLines,
  `}`,
  ``,
  `// LocaleKeys 是全部基键（排序后）：三版用同一个数卡跨版一致。`,
  `var LocaleKeys = []string{${locale.LOCALE_KEYS.map(gq).join(", ")}}`,
  ``,
  `var pluralKeys = []string{${locale.PLURAL_KEYS.map(gq).join(", ")}}`,
  ``,
  `// DecimalCommaCodes / GroupSpaceCodes 是分隔符口径，与 Web 版 number.ts 同一张表。`,
  `var DecimalCommaCodes = []string{${number.DECIMAL_COMMA_CODES.map(gq).join(", ")}}`,
  ``,
  `var GroupSpaceCodes = []string{${number.GROUP_SPACE_CODES.map(gq).join(", ")}}`,
  ``,
  `var pluralForms = map[string][]string{`,
  ...codes.map((c) => `\t${gq(c)}: {${(locale.PLURAL_FORMS[c] ?? []).map(gq).join(", ")}},`),
  `}`,
  ``,
].join("\n");

writeFileSync(resolve(goRoot, "internal/model/locales_gen.go"), localeSrc, "utf8");

// ---------------------------------------------------------------- render 基线
// 离线混音核是逐字节的对拍对象：这里把 Web 版 renderMix 的产物压成
// "头若干样本 + 尾若干样本 + 全样本绝对值和"，够把任何一处数学漂移钉死，又不会把仓库塞满。
const RENDER_SECONDS = 0.25;
const RENDER_RATE = 48000;
const RENDER_IDS = ["a440", "phase", "rock", "bgm", "voice"];
const renderCases = {};
for (const id of RENDER_IDS) {
  // 走一遍真实的模型路径：applyPreset 会把缺省的调制字段填成默认值，
  // 直接摊预设对象会让 phase 变成 undefined，整段渲染出 NaN。
  const mm = new mixerModel.MixerModel();
  mm.applyPreset(id);
  mm.setMaster(0.45);
  const res = render.renderMix(mm.list(), () => true, mm.master, RENDER_SECONDS, RENDER_RATE);
  const wav = render.encodeWav(res);
  const ints = [];
  for (let i = 44; i < wav.length; i += 2) ints.push((wav[i] | (wav[i + 1] << 8)) - (wav[i + 1] & 0x80 ? 65536 : 0));
  let sum = 0;
  for (const v of ints) sum += Math.abs(v);
  renderCases[id] = {
    frames: res.frames,
    rate: res.sampleRate,
    head: ints.slice(0, 1024),
    tail: ints.slice(-256),
    absSum: sum,
    peak: res.peak,
  };
}

// ---------------------------------------------------------------- fixtures
mkdirSync(resolve(goRoot, "internal/model/testdata"), { recursive: true });
writeFileSync(
  resolve(goRoot, "internal/model/testdata/web-constants.json"),
  JSON.stringify(
    {
      presets: presets.PRESETS,
      environments: envs.ENVIRONMENTS,
      waves: channel.WAVES,
      freqMin: channel.FREQ_MIN,
      freqMax: channel.FREQ_MAX,
      maxChannels: channel.MAX_CHANNELS,
      phaseMax: channel.PHASE_MAX,
      lfoRateMax: channel.LFO_RATE_MAX,
      lfoPhaseDeg: channel.LFO_PHASE_DEG,
      envStageMax: channel.ENV_STAGE_MAX,
      mediaSlotCount: channel.MEDIA_SLOT_COUNT,
      noiseTableSize: noise.NOISE_TABLE_SIZE,
      noiseStart: [0, 1, 5, 11, -3].map((i) => noise.noiseStartAt(i)),
      noisePinkHead: Array.from(noise.noiseTable("pink").slice(0, 8)),
      noiseBrownTail: Array.from(noise.noiseTable("brown").slice(-8)),
      noiseWhiteHead: Array.from(noise.noiseTable("white").slice(0, 8)),
      lfoTableSize: modulation.LFO_TABLE_SIZE,
      lfoSample: [0, 0.125, 0.25, 0.5, 0.999].map((p) =>
        modulation.lfoSample(modulation.lfoTable(), p)
      ),
      stageK: [0, 0.01, 0.5, 8].map((d) => modulation.stageK(d, 48000)),
      decimalComma: number.DECIMAL_COMMA_CODES,
      groupSpace: number.GROUP_SPACE_CODES,
      localeCount: locale.LOCALE_KEYS.length,
      render: renderCases,
      envFreqMax: envs.FREQ_MAX,
      irSeconds: envs.ENVIRONMENTS.map((e) => envs.irSeconds(e)),
      wetLevel: envs.ENVIRONMENTS.map((e) => envs.wetLevel(e, 0.7)),
    },
    null,
    2
  ),
  "utf8"
);

// 生成物也过一遍 gofmt：模板里的缩进很容易和 gofmt 的口径打架，
// 否则每次重跑都会把整仓标成"已修改"。
try {
  execFileSync(
    process.platform === "win32" ? "gofmt.exe" : "gofmt",
    ["-w", resolve(goRoot, "internal/model/presets_gen.go"), resolve(goRoot, "internal/model/locales_gen.go")],
    { stdio: "inherit" },
  );
} catch {
  console.log("gofmt 不在 PATH，生成物保持原样");
}

console.log(
  `presets=${presets.PRESETS.length} locales=${codes.length} keys=${locale.LOCALE_KEYS.length} ` +
  `variants=${allKeys.length - locale.LOCALE_KEYS.length}`
);
