#!/system/bin/sh
pkill -f "weatherd -listen" 2>/dev/null
rm -rf /data/local/tmp/htcweather
