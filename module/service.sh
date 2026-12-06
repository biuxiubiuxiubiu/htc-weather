#!/system/bin/sh
MODDIR=${0%/*}
DATA=/data/local/tmp/htcweather
mkdir -p "$DATA"
i=0
while [ "$(getprop sys.boot_completed)" != "1" ] && [ $i -lt 180 ]; do
  sleep 1
  i=$((i+1))
done
sleep 3

# hosts entries are persisted into the systemless-hosts module by customize.sh,
# so /etc/hosts already resolves our domains at boot. Do not bind-mount here:
# a bind mount from /data/tmp gets shell_data_file context and netd ignores it.

chmod 755 "$MODDIR/system/bin/weatherd" 2>>"$DATA/boot.log"
pkill -f "weatherd -listen" 2>/dev/null
sleep 1
nohup "$MODDIR/system/bin/weatherd" -listen 127.0.0.1:443 -cert "$MODDIR/certs/server.pem" -key "$MODDIR/certs/server-key.pem" -data "$DATA" -log "$DATA/weatherd.log" >>"$DATA/boot.log" 2>&1 &
echo "weatherd started: $(date)" >> "$DATA/boot.log"
