# htc-weather — HTC U11+ 天气复活模块

> 让 HTC Sense 原厂天气 App 在 HTC 关停天气服务后继续工作。
> A local, self-hosted replacement backend for the stock HTC Weather app.

HTC 于 **2025-12-18** 停止支持 HTC 天气。原厂 App 依赖的四个后端全部失效：

| 后端 | 状态 |
|---|---|
| `api.accuweather.com` | 返回 401（HTC 的 key 被吊销） |
| `htc2.accu-weather.com` | 已下线 |
| `htc-mobile.mywtv.cn` | DNS 不再解析 |
| `webapi.weather.com.cn` | appid 失效 |

本项目在手机本地跑一个 **AccuWeather 兼容服务**（`weatherd`），用 hosts 把上述域名劫持到
`127.0.0.1:443`，自签 CA 装入系统信任库，让原厂 App 以为后端还在。

## 适用机型

- HTC U11+（`htc_ocmdugl` / ocm），Android 9，Sense 9
- 其他 HTC Sense 机型理论可用，但 `customize.sh` 的 hosts 写入方式依赖 Magisk systemless hosts

## 依赖

- Magisk（root）
- **Magisk 设置里开启 “Systemless hosts”**（否则 hosts 条目无处写入，模块不会生效）
- 无需 Xposed / LSPosed

## 架构

```
HTC Weather.apk
   │ HTTPS (api.accuweather.com / htc2.accu-weather.com)
   ▼
/system/etc/hosts → 127.0.0.1
   ▼
weatherd (Go, arm64, root) :443 TLS
   ├─ /locations/v1/cities/geoposition/search.json  ← BigDataCloud 反查
   ├─ /locations/v1/search                          ← Open-Meteo geocoding
   ├─ /locations/v1/{key}
   ├─ /currentconditions/v1/{key}
   ├─ /forecasts/v1/daily/10day/{key}
   ├─ /forecasts/v1/hourly/12hour/{key}
   └─ /widget/htc2/city-find.asp                    ← XML
   ▼
MET Norway (api.met.no)   数据源
```

LocationKey 用 14 位数字编码经纬度（7+7），可逆、无状态，不依赖 AccuWeather 的数字 key。

## 安装

1. Magisk → 设置 → 打开 **Systemless hosts**。
2. 下载 Release 里的 `htcweather-v1.0.0.zip`，在 Magisk App 里刷入，或：
   ```
   adb push htcweather-v1.0.0.zip /data/local/tmp/
   adb shell su -c "magisk --install-module /data/local/tmp/htcweather-v1.0.0.zip"
   ```
3. 重启（模块文件在开机时挂载；已挂载模块的更新会走 `modules_update`，也需要重启）。

首次安装时 `customize.sh` 会把 4 个域名追加到
`/data/adb/modules/hosts/system/etc/hosts`。

## 验证

```bash
adb shell ping -c1 api.accuweather.com        # 应解析到 127.0.0.1
adb shell ps -A | grep weatherd               # 应有 root 进程
adb shell cat /data/local/tmp/htcweather/weatherd.log   # 请求日志
```

打开天气 App，已保存的城市应能刷新。App 自身的同步日志：
`/data/user/0/com.htc.Weather/files/weatherlog/weather.log`，成功时是
`status: true, result: 1`。

## 卸载 / 回滚

- Magisk 里删除 `htcweather` 模块 → 重启。
- hosts 里的 4 行可手动删除。
- 本模块**不会**修改 App 数据库。若你手动改过 city code（见下），请用备份恢复。

## 关于 App 城市列表

部分机型/版本的 App 会把 `ASI|HK|HK---|HONG KONG` 这类字符串代码在内部转换成
AccuWeather 数字 key，而我们无法复现那张映射表。此时需要把
`/data/data/com.htc.Weather/databases/weather.db` 的 `location.code` 改成
14 位 lat/lon key（例如 `11228302941500`），App 才会把 key 原样传回来。

> 这是可选的兼容步骤，取决于你的 App 版本。改动前务必备份数据库。

## 构建

需要 Go 1.22+、Python 3、已生成的 `certs/`。

```bash
# 生成证书（仅第一次；CA 私钥留在本地，不要提交）
go run ./cmd/certgen certs

# 交叉编译
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w" -o out/weatherd-arm64 ./cmd/weatherd

# 打包 Magisk 模块
python package.py v1.0.0 10000
```

## 已知限制

- 锁屏“当前位置”卡片可能仍显示不可用（type-3 条目被 App 退避后不会自动重试）。
- 数据源是 MET Norway（全球、免 key），国内城市精度一般；可替换为和风/CMA。
- 日出日落为近似计算，`AirAndPollen` 为占位值。
- 天气文案为中文，App 的本地化可能覆盖部分字段。

## 安全说明

- `weatherd` 只监听 `127.0.0.1:443`，不对外网开放。
- 模块自带一个**本地自签 CA** 和服务器证书；Release 包内的 `certs/server-key.pem`
  是共享的本地密钥。它只在“设备已安装该 CA”的前提下有意义，且服务只绑定回环地址。
  如果你介意，可以 fork 后用自己的 `certgen` 重新生成一套证书再打包。
- CA 私钥 `certs/ca-key.pem` 不随仓库或 Release 分发。

## 免责声明

仅供个人学习与设备修复使用，与 HTC / AccuWeather / MET Norway 无关。
刷机有风险，请自行备份 boot / data。

## 许可证

MIT License，见 [LICENSE](LICENSE)。
