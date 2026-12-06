#!/system/bin/sh
# Runs inside magiskd during module install (full access to /data/adb).
# Persist our entries into the systemless-hosts backing file so they are
# mounted at post-fs-data (before netd reads /etc/hosts) on every boot.
HOSTS=/data/adb/modules/hosts/system/etc/hosts
mkdir -p /data/local/tmp/htcweather
if [ -f "$HOSTS" ]; then
  cp "$HOSTS" /data/local/tmp/htcweather/hosts.orig 2>/dev/null
  for h in api.accuweather.com htc2.accu-weather.com htc-mobile.mywtv.cn 3g.mywtv.cn; do
    grep -q " $h\$" "$HOSTS" || echo "127.0.0.1 $h" >> "$HOSTS"
  done
  echo "hosts entries appended" >> /data/local/tmp/htcweather/install.log
else
  echo "hosts module not found" >> /data/local/tmp/htcweather/install.log
fi
