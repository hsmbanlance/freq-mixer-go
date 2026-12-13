#!/bin/bash
# 在 WSL 里验 freq-mixer 的 linux/amd64 产物。
# 不依赖 xprop/pactl（这台 WSL 没装）：直接读 /proc/<pid>/maps，
# 看 GTK 有没有真加载、WebKitGTK 有没有被牵连进来。
cd /mnt/e/QoderVibe/freq-mixer-go/build/linux-amd64 || exit 1

nohup ./freq-mixer >/tmp/fm.log 2>&1 &
p=$!
sleep 8

if ! kill -0 "$p" 2>/dev/null; then
  echo "alive: NO"; cat /tmp/fm.log; exit 1
fi
echo "alive: yes pid=$p"

echo "--- mapped libraries ---"
for want in libgtk-3 libgdk-3 libwayland-client libX11 libgbm libwebkit2gtk libjavascriptcore; do
  n=$(grep -c "/$want" "/proc/$p/maps" 2>/dev/null)
  printf "%-24s %s\n" "$want" "$([ "$n" -gt 0 ] && echo "loaded ($n)" || echo "not loaded")"
done

echo "--- graceful close ---"
kill -TERM "$p" 2>/dev/null
sleep 3
kill -0 "$p" 2>/dev/null && { echo "survived SIGTERM"; kill -9 "$p"; } || echo "exited on SIGTERM"

echo "--- stderr (EGL/MESA noise filtered) ---"
grep -v "libEGL warning\|MESA: error" /tmp/fm.log | grep -v '^$' | head -6
