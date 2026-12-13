// Node 的原生 TS 剥离能读 .ts，但不认 TS 里省略扩展名的相对 import。
// 这里只补这一步：把 "./channel" 指到 "./channel.ts"，别的交给默认 loader。
import { existsSync } from "node:fs";
import { dirname, resolve as resolvePath } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

export async function resolve(specifier, context, next) {
  if (specifier.startsWith(".") && !/\.[A-Za-z]+$/.test(specifier)) {
    const abs = resolvePath(dirname(fileURLToPath(context.parentURL)), `${specifier}.ts`);
    if (existsSync(abs)) return next(pathToFileURL(abs).href, context);
  }
  return next(specifier, context);
}
