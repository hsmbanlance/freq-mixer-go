// 从模块缓存里逐字抽取依赖的许可原文，生成 THIRD-PARTY-NOTICES.md。
// 手抄容易把版权行写错，而这份文件的用处恰恰在于"原文随发行版一起分发"。
//
//	node tools/notices.mjs
//
// 范围取自 go list -deps ./...：只看真正编进二进制的包目录，并从该目录向上取
// 最近的许可文件作为其依据。整棵树去扫会把 example、未用的插件里的 LICENSE 一起捞进来，
// 那份清单反而看不出到底分发了什么。
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, readFileSync, readdirSync, statSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = resolve(fileURLToPath(import.meta.url), "..");
const root = resolve(here, "..");
const go = (args) => execFileSync("go", args, { cwd: root, encoding: "utf8" });
const modCache = go(["env", "GOMODCACHE"]).trim();
const goroot = go(["env", "GOROOT"]).trim();
const ourModule = go(["list", "-m", "-f", "{{.Path}}", "github.com/qoder/freqmixer"]).trim();

// 大小写不敏感：Go 生态里 LICENSE / license.md / UNLICENSE 都有人用。
const licenseName = /^(license|licence|copying|unlicense|notice|notices)(\.(md|txt))?$/i;
const licenseHere = (dir) => {
  let names;
  try {
    names = readdirSync(dir);
  } catch {
    return [];
  }
  return names
    .filter((n) => licenseName.test(n))
    .filter((n) => {
      try {
        return statSync(join(dir, n)).isFile() && statSync(join(dir, n)).size < 200_000;
      } catch {
        return false;
      }
    })
    .sort();
};

const kindOf = (name, text) => {
  const t = text.replace(/\s+/g, " ");
  // 双许可要如实写：go-text/typesetting 让人二选一，标成单一 Unlicense 会少说一条路。
  if (/UNLICENSE or\s+the BSD license/i.test(t)) return "Unlicense / BSD-3-Clause（任选）";
  if (/^unlicense/i.test(name) || t.includes("free and unencumbered software released into the public domain")) return "Unlicense";
  if (/^notice/i.test(name)) return "NOTICE";
  if (t.includes("Apache License") && t.includes("Version 2.0")) return "Apache-2.0";
  if (t.includes("Permission is hereby granted, free of charge")) return "MIT";
  if (t.includes("Redistribution and use in source and binary forms") && t.includes("Neither the name")) return "BSD-3-Clause";
  if (t.includes("Redistribution and use in source and binary forms")) return "BSD-2-Clause";
  if (t.includes("Internet Systems Consortium")) return "ISC";
  return "未识别（原文照录）";
};

// moduleRoot 把包目录切回 $GOMODCACHE/<path>@<version>。
const moduleRootOf = (dir) => {
  let d = dir;
  for (;;) {
    const parent = dirname(d);
    if (parent === d) return "";
    if (/@[^\\/]+$/.test(d)) return d;
    d = parent;
  }
};

// 每个依赖模块 → 实际链接的包目录集合。
// 逐个发布目标都跑一遍取并集：golang.org/x/net 只在 Windows 的构建图里被链接，
// 单看一台机器生成的清单，到了另一台机器上就对不上，CI 的比对必然失败。
// 并集只会多列不会漏列，对"随包分发声明"这件事是安全方向。
const targets = [
  ["windows", "amd64"],
  ["linux", "amd64"],
  ["android", "arm64"],
];
const linked = new Map();
for (const [goos, goarch] of targets) {
  const out = execFileSync("go", ["list", "-deps", "-f", "{{if .Module}}{{.Module.Path}}\t{{.Dir}}{{end}}", "./..."], {
    cwd: root,
    encoding: "utf8",
    env: { ...process.env, GOOS: goos, GOARCH: goarch, CGO_ENABLED: "0" },
  });
  for (const line of out.split("\n")) {
    const [path, dir] = line.split("\t");
    if (!path || !dir || path === ourModule) continue;
    if (!linked.has(path)) linked.set(path, new Set());
    linked.get(path).add(dir.replace(/\\/g, "/"));
  }
}

// 交叉目标的依赖未必在这台机器上缓存过（Windows 用的 x/net 在 Linux runner 上就没下载），
// 少了就会静默漏一条声明，所以先按需补齐缓存。
const versions = new Map(
  go(["list", "-m", "-f", "{{.Path}} {{.Version}}", "all"])
    .split("\n")
    .map((l) => l.trim().split(/\s+/))
    .filter(([p, v]) => p && v && v !== "(devel)"),
);
for (const path of linked.keys()) {
  const version = versions.get(path);
  if (!version) continue;
  if (existsSync(join(modCache, `${path}@${version}`))) continue;
  execFileSync("go", ["mod", "download", `${path}@${version}`], { cwd: root, stdio: "inherit" });
}

const texts = new Map();
const idOf = (text) => {
  const key = createHash("sha256").update(text).digest("hex").slice(0, 12);
  if (!texts.has(key)) texts.set(key, { text, usedBy: [] });
  return key;
};

const rows = [];
const addFile = (label, version, rel, text, note) => {
  const kind = kindOf(rel, text);
  const id = idOf(text);
  texts.get(id).usedBy.push(`${label} (${rel})`);
  rows.push({ label, version, kind, id, rel, note });
};

// 从包目录往上走，取第一层遇到的许可文件：那才是管辖这段代码的文本。
// 模块根的 NOTICE 另外收，Apache-2.0 第 4(d) 条要求转述它的内容。
for (const [path, dirs] of [...linked].sort(([a], [b]) => a.localeCompare(b))) {
  const roots = [...dirs].map(moduleRootOf);
  const modRoot = roots.find((r) => r) || "";
  const moduleVersion = versions.get(path) || modRoot.slice(modRoot.lastIndexOf("@") + 1);
  const seen = new Set();
  const notices = [];
  const take = (dir, name) => {
    const rel = dir === modRoot ? name : `${dir.slice(modRoot.length + 1).replace(/\\/g, "/")}/${name}`;
    if (seen.has(rel)) return;
    seen.add(rel);
    addFile(path, moduleVersion, rel, readFileSync(join(dir, name), "utf8").trimEnd(), "");
  };
  for (const dir of [...dirs].sort()) {
    let d = dir;
    for (;;) {
      const found = licenseHere(d).filter((n) => !/^notice/i.test(n));
      if (found.length) {
        for (const n of found) take(d.replace(/\\/g, "/"), n);
        break;
      }
      if (!d.startsWith(modRoot) || d === modRoot) break;
      d = dirname(d);
    }
    for (const n of licenseHere(dir).filter((x) => /^notice/i.test(x))) take(dir.replace(/\\/g, "/"), n);
  }
  // 一个都没捞着（模块没有 per-package 许可，只在根上）：退回模块根的那份。
  if (!seen.size) for (const n of licenseHere(modRoot)) take(modRoot, n);
  // 根上也没有：明确写出来，别让它静默消失在读清单的人眼前。
  if (!seen.size) rows.push({ label: path, version: moduleVersion, kind: "未找到许可文本", id: "", rel: "—", note: "需人工确认" });
}

// Go 运行时与标准库同样是静态链接的，BSD-3 的版权声明要随二进制分发。
// 只取 GOROOT/LICENSE：整棵树里翻会捞进 Go 自己 vendor 的第三方库，那些不进产物。
addFile("Go 标准库与运行时", go(["version"]).trim().split(/\s+/)[2], "LICENSE",
  readFileSync(join(goroot, "LICENSE"), "utf8").trimEnd(), "编译器与标准库，静态链接");

const marks = new Map();
let next = 0;
for (const key of texts.keys()) marks.set(key, String.fromCharCode(65 + next++));
const letter = (key) => marks.get(key);
const hasNotice = rows.some((r) => r.kind === "NOTICE");

// 模块图里但不进二进制的依赖：列出来，免得读清单的人以为它们也跟着分发。
const inBuild = new Set(rows.map((r) => r.label));
const graphOnly = go(["list", "-m", "-f", "{{.Path}} {{.Version}}", "all"])
  .split("\n")
  .map((l) => l.trim().split(/\s+/))
  .filter(([p, v]) => p && v && v !== "(devel)" && p !== ourModule && !inBuild.has(p))
  .sort(([a], [b]) => a.localeCompare(b));

const md = [];
md.push("# 第三方许可声明 / Third-Party Notices");
md.push("");
md.push("本文件由 `node tools/notices.mjs` 从 Go 模块缓存逐字生成，请勿手改。");
md.push("它随应用一起分发（见 `mygo.json` 的 `resources` 第一项），覆盖二进制里静态链接的全部第三方代码。");
md.push("");
md.push("范围是三个发布目标（windows/amd64、linux/amd64、android/arm64）实际链接的包的并集：");
md.push("依赖集合随 GOOS 变，例如 `golang.org/x/net` 只出现在 Windows 的构建图里。取并集意味着");
md.push("某个平台的包里可能少列一项，但绝不会漏列——同一份清单在所有平台上生成结果一致。");
md.push("");
md.push("本应用自身的代码采用 MIT 许可，见仓库根目录的 `LICENSE`。");
md.push("");
md.push("## 依赖清单");
md.push("");
md.push("`原文` 指向下面按内容去重后的编号：同一份 Apache 全文在多个依赖里重复列出没有意义。");
md.push("");
md.push("| 模块 | 版本 | 许可 | 依据文件 | 原文 |");
md.push("| --- | --- | --- | --- | --- |");
for (const r of rows) {
  md.push(`| \`${r.label}\` | ${r.version} | ${r.kind}${r.note ? `（${r.note}）` : ""} | \`${r.rel}\` | ${letter(r.id)} |`);
}
md.push("");
md.push(hasNotice
  ? "有依赖附带 NOTICE 文件，已按 Apache-2.0 第 4(d) 条在下文原文照录。"
  : "实际链接的依赖里没有附带 NOTICE 文件的，因此 Apache-2.0 第 4(d) 条无额外内容需要转述。");
md.push("");
md.push("Linux 上的 GTK3、Pango、fontconfig 由运行时动态装载，不属于本清单：其用法与任意 GTK 程序相同。");
md.push("应用不打包任何字体文件（中文有没有字形由 fontconfig 决定，见 `mygo.json` 的 `linux.depends`），");
md.push("也不含任何录音采样——所有音频都由代码合成。");

if (graphOnly.length) {
  md.push("");
  md.push("## 未进入二进制的依赖");
  md.push("");
  md.push("以下模块出现在模块图或测试依赖里，不参与构建产物，仅列出以免误读：");
  md.push("");
  for (const [p, v] of graphOnly) md.push(`- \`${p}\` ${v}`);
}

md.push("");
md.push("## 许可原文");
md.push("");
for (const [key, t] of texts) {
  md.push(`### ${marks.get(key)}. ${kindOf("", t.text)}`);
  md.push("");
  md.push(`适用于：${[...new Set(t.usedBy)].map((u) => `\`${u}\``).join("、")}`);
  md.push("");
  md.push("```");
  md.push(t.text);
  md.push("```");
  md.push("");
}

const out = join(root, "THIRD-PARTY-NOTICES.md");
writeFileSync(out, md.join("\n") + "\n", "utf8");
console.log(`已写出 ${out}：${rows.length} 行条目，${texts.size} 份去重后的原文，${graphOnly.length} 个不入库的模块`);
