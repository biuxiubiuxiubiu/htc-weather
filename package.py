import zipfile, os, re, sys
base = os.path.dirname(os.path.abspath(__file__))
ver = sys.argv[1] if len(sys.argv) > 1 else "v0.0"
code = sys.argv[2] if len(sys.argv) > 2 else "1"
prop = open(os.path.join(base, "module/module.prop"), encoding="utf-8").read()
prop = re.sub(r"version=v[\d.]+", "version=" + ver, prop)
prop = re.sub(r"versionCode=\d+", "versionCode=" + code, prop)
out = os.path.join(base, "out", "htcweather-" + ver + ".zip")
files = {
    "module.prop": (prop.encode(), 0o644),
    "customize.sh": (open(os.path.join(base,"module/customize.sh"),"rb").read(), 0o755),
    "service.sh": (open(os.path.join(base,"module/service.sh"),"rb").read(), 0o755),
    "uninstall.sh": (open(os.path.join(base,"module/uninstall.sh"),"rb").read(), 0o755),
    "system/bin/weatherd": (open(os.path.join(base,"out/weatherd-arm64"),"rb").read(), 0o755),
    "system/etc/security/cacerts/c82cc10e.0": (open(os.path.join(base,"certs/ca.pem"),"rb").read(), 0o644),
    "certs/server.pem": (open(os.path.join(base,"certs/server.pem"),"rb").read(), 0o644),
    "certs/server-key.pem": (open(os.path.join(base,"certs/server-key.pem"),"rb").read(), 0o600),
}
meta = {
    "META-INF/com/google/android/update-binary": "#!/sbin/sh\numask 022\nOUTFD=$2\nZIPFILE=$3\nmount /data 2>/dev/null\n. /data/adb/magisk/util_functions.sh\ninstall_module\nexit 0\n",
    "META-INF/com/google/android/updater-script": "#MAGISK\n",
}
with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
    for arc, (data, mode) in files.items():
        zi = zipfile.ZipInfo(arc, date_time=(2026, 11, 30, 12, 0, 0))
        zi.external_attr = (mode & 0xFFFF) << 16
        z.writestr(zi, data)
    for arc, text in meta.items():
        zi = zipfile.ZipInfo(arc, date_time=(2026, 11, 30, 12, 0, 0))
        zi.external_attr = (0o755 if arc.endswith("update-binary") else 0o644) << 16
        z.writestr(zi, text)
print(out, os.path.getsize(out))
