# 天气可视化大屏 · Weather Big Screen

一个以「温州未来 7 天天气预报」为信息结构参考的**浅色简洁风**天气可视化大屏。后端使用 **Go 标准库**，前端为原生 HTML / CSS / JS + 内嵌 SVG，全部静态资源通过 `embed` 打进同一个二进制，**单个 Docker 容器即可运行**。

天气 API 没有写死在程序里：所有数据源都实现同一个 `Adapter` 接口，通过统一的 REST API 对外输出同一套天气模型。**数据源和 API Key 可以直接在网页右上角的「数据源」面板中填写、切换和保存**，无需改环境变量或重建容器；同时支持缓存、故障转移、过期缓存兜底与健康状态展示。

![大屏预览](docs/screenshot.png)

---

## 功能亮点

- **现代浅色大屏**：冷灰画布 + 白色卡片 + 单一蓝色强调色，编辑式字号层级与发丝边框；内容区为居中的 1040px 窄栏，按内容自然高度纵向滚动。信息自上而下为「顶栏 → 本周概览 → 风险提示条 → 未来 7 天 → 气温与降水走势 → 每日详情 → 页脚」；风险提示前置到概览之后，让预警信息先于逐日内容被读到。适配 1920/1440/1366 桌面、平板与手机。
- **本周概览**：84px 大号今日实况温度 + 天气图标、状况与体感说明，右侧为本周节奏标题与说明，下方一条四项周统计（周最高 / 周最低 / 降水峰值 / 紫外线峰值）。
- **未来 7 天卡片**：7 张等宽圆角卡片显示日期、星期（今天标注）、天气图标、状况、最高/最低温与「降水 xx% · UV x」；今日浅蓝描边、选中卡片深色反白，并与图表、详情表联动。窄屏改 4 列，≤560px 变为横向滑动条（滚动吸附）。
- **气温与降水走势图**：内嵌 SVG 双折线（最高 / 最低温）+ 降水概率柱，图例、悬浮十字线与详情浮层，选中日期高亮。
- **每日详情表**：浅色细分隔线的 8 列网格——日期·星期、天气状况、气温 高/低、风力风向、降水概率（进度条）、紫外线（`数值 · 单字等级` 分级胶囊徽标，弱 / 中 / 高 / 强 / 极 依次为绿 / 琥珀 / 红 / 红 / 紫，全列统一宽度且文字居中）、穿衣建议、防晒建议；选中行浅蓝底 + 3px 左侧强调条，建议文案按日生成；≤900px 自动改为卡片式排布。
- **网页内直接设置数据源**：点击右上角「数据源」→ 选择适配器 → 填写 API Key / API Host / API 地址 → 保存并应用；可勾选自动故障转移，可一键清除已保存的密钥。密钥只写不读，页面与接口不回显明文。
- **配置持久化**：网页保存的设置写入 `/app/data/settings.json`，由挂载到该目录的宿主机目录或 Docker 卷保存，重启容器后仍然生效；环境变量作为初始默认值，网页设置优先。
- **可切换数据源适配器**：设置面板提供 Open-Meteo（免密钥，默认）、和风天气、OpenWeatherMap 三个可配置适配器，统一 REST 输出；离线演示数据仅作为服务端回退链末位兜底，不在设置面板中列出。
- **故障转移与缓存**：首选源失败时按回退链自动尝试其他已配置源；全部失败时返回上次缓存；页面用琥珀色提示明确标注「已回退 / 缓存数据 / 演示数据」。
- **数据驱动的建议**：逐日穿衣、防晒建议（展示在详情表对应列），周统计、天气节奏文案、风险提示全部由预报数据动态生成，不针对某个城市写死。
- **风险提示完整展示**：识别出的提示逐条列出（等级徽标 + 标题 + 说明），不折叠、不依赖悬停；桌面为纵向列表，窄屏换行完整显示。
- **图表联动**：点击逐日速览卡片、详情表行或图表区域，三处选中态同步；图表支持悬浮十字线与详情浮层。
- **零外部依赖**：Go 无第三方模块；前端无 CDN、无外部字体、无图片请求，断网环境也可展示（配合演示数据适配器）。
- **容器友好**：多阶段构建、静态二进制、非 root 运行、内置 `HEALTHCHECK`。

---

## 快速开始

### 1. Docker Compose（推荐，无需 .env）

下面是仓库里 `compose.ghcr.yaml` 的完整内容，直接拉取 GHCR 镜像，环境变量全部写死、没有任何 `${...}` 变量引用，也不需要 `.env` 文件：

```yaml
services:
  weather-bigscreen:
    image: ghcr.io/adaier1/myweather:latest
    container_name: weather-bigscreen
    ports:
      - "8080:8080"                 # 宿主机 8080 → 容器内 8080
    environment:
      WEATHER_ADDR: ":8080"         # 容器内监听地址，固定 8080
      WEATHER_DEFAULT_CITY: "wenzhou"
      WEATHER_DEFAULT_SOURCE: "open-meteo"      # 免密钥，开箱即用
      WEATHER_FALLBACK_SOURCES: "open-meteo,qweather,openweathermap,mock"
      WEATHER_ENABLE_FALLBACK: "true"
      WEATHER_CACHE_TTL: "10m"
      WEATHER_HTTP_TIMEOUT: "12s"
      CORS_ALLOWED_ORIGINS: "*"
      WEATHER_SETTINGS_FILE: "/app/data/settings.json"
      OPEN_METEO_BASE_URL: "https://api.open-meteo.com/v1"
      OPENWEATHERMAP_BASE_URL: "https://api.openweathermap.org/data/3.0"
    volumes:
      - ./data:/app/data           # 宿主机 ./data，网页保存的配置持久化在此
    restart: unless-stopped
```

```bash
docker compose -f compose.ghcr.yaml up -d
# 打开 http://localhost:8080
docker compose -f compose.ghcr.yaml logs -f weather-bigscreen
docker compose -f compose.ghcr.yaml down
```

> 数据源 API Key 等敏感项不写进文件，在网页右上角「数据源」里设置，会写入宿主机 `./data/settings.json`（容器内 `/app/data/settings.json`）。`data/` 已加入 `.gitignore`，不会被提交；`docker compose -f compose.ghcr.yaml down` 不会删除该目录。

### 2. Docker CLI

```bash
docker build --build-arg VERSION=3.0.0 -t weather-bigscreen:3.0.0 .
docker run -d --name weather-bigscreen \
  -p 8080:8080 \
  -v ./data:/app/data \
  weather-bigscreen:3.0.0
```

> 不依赖 `.env`：默认数据源 Open-Meteo 免密钥，其它数据源在网页里设置即可。容器内始终监听 `8080`（由 `WEATHER_ADDR=:8080` 指定），宿主机端口由 `-p` 左侧决定。Windows 上若 `-v ./data` 无法解析，换成绝对路径如 `-v C:/Users/admin/Desktop/weather/data:/app/data`。

### 3. 本地直接运行

需要 Go 1.22+：

```bash
go run ./cmd/server
# 默认使用 Open-Meteo（免密钥），打开 http://localhost:8080

# 离线演示模式
WEATHER_DEFAULT_SOURCE=mock go run ./cmd/server
# 或直接打开 http://localhost:8080/?source=mock
```

Windows PowerShell 可使用 `$env:WEATHER_DEFAULT_SOURCE="mock"; go run ./cmd/server`。

---

## GitHub Actions 与 GHCR 部署（无需 .env）

仓库内置 `.github/workflows/docker-ghcr.yml`，**只在手动触发时构建**：打开仓库 `Actions` 页 → 选择 `Build & Push Docker image to GHCR` → `Run workflow`。

| 输入项 | 默认值 | 说明 |
|---|---|---|
| `version` | `3.0.0` | 镜像版本标签，同时作为 `Dockerfile` 的 `VERSION` 构建参数写入二进制版本号 |
| `platforms` | `linux/amd64,linux/arm64` | 通过 QEMU + Buildx 构建的多架构平台 |

工作流用 `GITHUB_TOKEN`（`packages: write`）登录 `ghcr.io`，`build-push-action` 推送镜像，并用 GHA 缓存加速后续构建。每次运行产出三个标签：`latest`、`3.0.0`（即输入的 `version`）、`sha-<短提交号>`，镜像地址为 `ghcr.io/adaier1/myweather`。运行结束后在 Actions 的 Summary 里可直接看到已推送的标签列表。

> 首次推送后，GHCR 会创建与仓库关联的包，默认可见性为私有。若要免登录拉取，请到仓库的 `Packages` 页面把 `myweather` 包可见性改为 Public（或在 `Package settings` 中确认已关联本仓库）；否则先执行 `docker login ghcr.io`。

配套的 `compose.ghcr.yaml` 直接拉取该镜像，**不需要 `.env` 文件，也没有任何 `${...}` 变量引用**：

```bash
docker compose -f compose.ghcr.yaml up -d
# 打开 http://localhost:8080
docker compose -f compose.ghcr.yaml pull && docker compose -f compose.ghcr.yaml up -d   # 更新镜像
docker compose -f compose.ghcr.yaml down
```

其中端口固定 `8080:8080`，运行默认值直接写在 `environment:` 中；数据源 API Key 等敏感项不写进文件，仍在网页右上角「数据源」里填写，由宿主机 `./data` 目录持久化。若需要固定到某个版本，把 `image` 的 `latest` 改成对应的版本标签即可。

---

## 数据源适配器

| ID | 名称 | 鉴权 | 最多天数 | 说明 |
|---|---|---|---|---|
| `open-meteo` | Open-Meteo | 网页填写 API 地址 / 可选商业 Key（免密钥） | 7 | 默认源。全球数值预报，一次返回当前天气、逐日气温、降水概率、风力、紫外线、日出日落 |
| `qweather` | 和风天气 QWeather | 网页填写 API Key + API Host | 7 | 国内中文天气描述，7 天逐日预报 + 实况。7 天接口不提供降水概率，UI 显示 `—`、图表跳过该日降水柱 |
| `openweathermap` | OpenWeatherMap | 网页填写 API Key（需开通 One Call 3.0） | 7（上游 8 天） | 当前天气、逐日预报、官方预警（`alerts` 优先展示） |
| `mock` | 演示数据（离线） | 无需配置 | 7 | 仅作为服务端回退链末位兜底，不在网页设置面板中列出；按城市纬度、季节、日期确定性生成，不访问网络，始终明确标注为演示数据 |

### 在网页中设置数据源

![数据源设置面板](docs/settings-panel.png)

1. 点击页面右上角的 **「数据源」** 胶囊，打开「数据源设置」抽屉。
2. 在列表中选择要使用的适配器，下方会显示该适配器的配置表单：
   - **Open-Meteo**：API 地址（默认 `https://api.open-meteo.com/v1`，留空恢复默认）、API Key（可选，免费非商业用途可不填）。
   - **和风天气**：API Key、API Host（和风天气控制台中的专属 Host，未写 `https://` 会自动补全）。
   - **OpenWeatherMap**：API Key、API 地址（默认 One Call 3.0 基地址）。
3. 点击 **「保存并应用」**。后端立即用新配置重建适配器、清空旧缓存并拉取天气；页面右上角的数据源名称、状态点、回退提示会同步更新。
4. **密钥只写不读**：已保存的 Key 不会回显在页面或接口中，只显示「已保存」标签；输入框留空表示保持原值，勾选「清除已保存的值」后保存即可删除。
5. **自动故障转移**：抽屉底部可开关；开启时首选源失败会按回退链自动尝试其他已配置源，关闭后只请求当前数据源。
6. **持久化**：保存的配置（含 API Key 明文）写入 `WEATHER_SETTINGS_FILE`（默认 `/app/data/settings.json`），重启后自动加载并覆盖环境变量默认值。环境变量仍可作为初始默认配置。

也可以用 REST API 完成同样的配置（详见下方 `PUT /api/v1/settings`）：

```bash
curl -X PUT http://localhost:8080/api/v1/settings \
  -H 'Content-Type: application/json' \
  -d '{"active_source":"mock","fields":{}}'
```

补充说明：

- `PUT /api/v1/source` 仍可用于快速切换当前生效数据源，但只改内存、不写配置文件；重启后以持久化设置为准。
- URL 临时覆盖：`http://localhost:8080/?source=mock&city=hangzhou`。仅影响当前页面的请求，不修改服务端配置；在抽屉中保存后覆盖会被清除。
- 若 `WEATHER_SETTINGS_FILE` 设为 `none`（或为空字符串），则改为内存模式：网页设置立即生效，但重启后恢复为环境变量默认值。

### 缓存、回退与健康状态

- **缓存**：按 `数据源 + 经纬度 + 天数` 缓存，默认 TTL `10m`（`WEATHER_CACHE_TTL`）。`GET /api/v1/weather?refresh=1` 跳过新鲜缓存强制回源。
- **回退链**：`首选源 → WEATHER_FALLBACK_SOURCES 中已配置且不重复的适配器`。默认顺序 `open-meteo,qweather,openweathermap,mock`；设为 `none` 或 `WEATHER_ENABLE_FALLBACK=false` 可关闭。
- **回退时的缓存**：首选源没有新鲜缓存时，会先重试首选源；失败后若某个回退源有新鲜缓存则直接使用，不再重复请求该回退源。
- **全部失败**：按回退链顺序查找过期缓存并返回（`meta.stale=true`）；没有任何缓存时返回 `502 upstream_unavailable`，`error.details.attempts` 列出每次尝试的原因。
- **页面提示**：`meta.fallback` 时顶部出现琥珀色「已回退 · xxx」提示与琥珀色状态点；`meta.stale` 时显示「缓存数据 · xxx」；`meta.cached` 时显示「缓存命中」。演示数据始终带「演示数据」标识。
- **健康状态**：每次适配器调用后更新 `GET /api/v1/sources` 中对应项的 `health`（`ok / error / unknown`、延迟、上次成功时间、连续失败次数、最近错误）。

### 新增一个适配器

1. 在 `internal/weather/` 新建 `adapter_xxx.go`，实现 `Adapter`：

   ```go
   type Adapter interface {
       ID() string
       Item() model.SourceItem
       Fetch(ctx context.Context, req model.ForecastRequest) (*model.RawForecast, error)
   }
   ```

2. `Fetch` 只负责把上游 REST 响应映射为 `RawForecast`（`Days []model.Day`、`Current *model.Current`、可选 `Alerts`）。图标、风向文字、风力等级、紫外线等级、穿衣 / 防晒建议、周统计与风险提示由共享的 `Enrich` 自动补齐。
3. 约定：`PrecipProb = -1`、`UVIndex = -1` 表示上游未提供该字段；`WeatherCode` 使用 WMO 代码（或参考 `adapter_openweathermap.go` / `adapter_qweather.go` 做映射）；`Condition`、`WindDir`、`WindScale` 留空时由 `Enrich` 填充，已填写则保留。
4. 在 `cmd/server/main.go` 的 `adapters` 列表中注册，并把 ID 加入 `WEATHER_FALLBACK_SOURCES` 默认值 / `.env.example` 即可。

---

## 配置项

| 环境变量 | 默认值 | 说明 |
|---|---|---|
| `WEATHER_ADDR` | `:8080` | 监听地址；未设置时兼容 `PORT` |
| `WEATHER_DEFAULT_CITY` | `wenzhou` | 默认城市 ID（见 `/api/v1/cities`，也支持中文名） |
| `WEATHER_DEFAULT_SOURCE` | `open-meteo` | 启动时生效的数据源 ID |
| `WEATHER_FALLBACK_SOURCES` | `open-meteo,qweather,openweathermap,mock` | 回退候选顺序；`none` 表示不回退 |
| `WEATHER_ENABLE_FALLBACK` | `true` | 是否启用故障转移 |
| `WEATHER_CACHE_TTL` | `10m` | 缓存时长（Go duration 语法，`0` 关闭缓存） |
| `WEATHER_HTTP_TIMEOUT` | `12s` | 单次上游请求超时 |
| `WEATHER_USER_AGENT` | `weather-bigscreen/1.0` | 请求上游时携带的 User-Agent |
| `CORS_ALLOWED_ORIGINS` | `*` | `/api/*` 允许的跨域来源，逗号分隔 |
| `WEATHER_SETTINGS_FILE` | `./data/settings.json`（容器内 `/app/data/settings.json`） | 网页保存的数据源设置文件；设为 `none` 关闭持久化 |
| `OPEN_METEO_BASE_URL` | `https://api.open-meteo.com/v1` | Open-Meteo REST 基地址 |
| `OPEN_METEO_API_KEY` | 空 | 可选商业 Key，设置后作为 `apikey` 参数发送 |
| `QWEATHER_API_KEY` | 空 | 和风天气 API Key |
| `QWEATHER_API_HOST` | 空 | 和风天气控制台中的专属 API Host，例如 `https://xxxx.re.qweatherapi.com` |
| `OPENWEATHERMAP_API_KEY` | 空 | OpenWeatherMap API Key（One Call 3.0 订阅） |
| `OPENWEATHERMAP_BASE_URL` | `https://api.openweathermap.org/data/3.0` | OpenWeatherMap REST 基地址 |

`QWEATHER_API_KEY` 与 `QWEATHER_API_HOST` 同时配置后才视为可用；`OPENWEATHERMAP_API_KEY` 非空即视为可用。未配置的适配器不会进入回退链，但会出现在 `/api/v1/sources` 中并给出 `config_hint`。以上数据源配置均可在网页抽屉中修改并持久化，网页保存的值优先于环境变量。

---

## REST API

- 基础路径：`/api/v1`，响应均为 `application/json; charset=utf-8`，API 响应带 `Cache-Control: no-store`。
- 错误格式：

  ```json
  {
    "error": {
      "code": "upstream_unavailable",
      "message": "所有天气数据源均不可用，请稍后重试或检查网络与数据源配置",
      "details": { "attempts": [{ "source": "open-meteo", "ok": false, "error": "..." }] }
    }
  }
  ```

### `GET /api/v1/weather`

| 参数 | 说明 |
|---|---|
| `city` | 内置城市 ID 或中文名，默认取服务端 `WEATHER_DEFAULT_CITY`；与 `lat/lon` 互斥 |
| `lat`, `lon` | 自定义位置，需同时提供；纬度 `-90..90`，经度 `-180..180` |
| `name`, `province`, `country`, `tz` | 自定义位置的附加信息；`tz` 为 IANA 时区，默认 `Asia/Shanghai` |
| `days` | `1..7`，默认 `7` |
| `source` | 仅本次请求使用的数据源 ID；省略则使用当前生效数据源 |
| `refresh` | `1/true/yes/on` 时跳过新鲜缓存，强制回源 |

```bash
# 默认城市 + 当前生效数据源
curl 'http://localhost:8080/api/v1/weather'

# 指定城市与数据源
curl 'http://localhost:8080/api/v1/weather?city=hangzhou&source=open-meteo'

# 自定义坐标、3 天预报
curl 'http://localhost:8080/api/v1/weather?lat=31.2304&lon=121.4737&name=上海&days=3'

# 强制刷新
curl 'http://localhost:8080/api/v1/weather?refresh=1'
```

响应结构（节选）：

```json
{
  "location": { "id": "wenzhou", "name": "温州", "province": "浙江", "latitude": 27.9939, "longitude": 120.6994, "timezone": "Asia/Shanghai" },
  "source": { "id": "open-meteo", "name": "Open-Meteo", "provider": "Open-Meteo", "homepage": "https://open-meteo.com/", "attribution": "天气数据由 Open-Meteo 提供（CC BY 4.0）", "demo": false },
  "current": { "temp_c": 7.5, "feels_like_c": 4.1, "humidity_pct": 54, "weather_code": 0, "condition": "晴", "icon": "sunny", "is_day": true, "wind_speed_kmh": 12.5, "wind_dir": "西北风", "wind_scale": "3级", "observed_at": "2026-12-20T16:15:00+08:00" },
  "days": [
    {
      "date": "2026-12-20", "weekday": "周日", "is_today": true,
      "weather_code": 61, "condition": "小雨", "icon": "rain",
      "temp_max_c": 9.1, "temp_min_c": 1.6,
      "precip_prob": 100, "precip_mm": 0,
      "wind_speed_kmh": 18.2, "wind_dir": "西北风", "wind_scale": "3级",
      "uv_index": 4.3, "uv_level": "中", "uv_advice": "涂 SPF15–20 防晒霜，戴遮阳帽/墨镜",
      "clothing_advice": "厚外套/棉衣＋毛衣，早晚加围巾；早晚温差大",
      "sunscreen_advice": "涂 SPF15–20 防晒霜，戴遮阳帽/墨镜"
    }
  ],
  "summary": {
    "headline": "气温先升后降，12/24最暖 19.5℃，3 天有降水，冷暖起伏明显",
    "rhythm": "未来7天先升后降，12/24最高 19.5℃、12/21最低 -0.7℃。预计 12/20、12/24、12/25有降水……",
    "trend": "先升后降",
    "stats": { "max_temp_c": 19.5, "max_temp_date": "2026-12-24", "min_temp_c": -0.7, "min_temp_date": "2026-12-21", "rainy_days": 3, "max_precip_prob": 100, "max_precip_date": "2026-12-20", "max_uv": 4.5, "max_uv_date": "2026-12-21", "max_wind_kmh": 18.2, "max_wind_scale": "3级" },
    "clothing_tips": [{ "title": "洋葱式穿衣", "text": "…" }],
    "uv_tips": [{ "title": "整体强度", "text": "…" }],
    "alerts": [{ "level": "warning", "title": "低温冰冻风险", "text": "…", "official": false }]
  },
  "meta": {
    "requested_source": "open-meteo", "active_source": "open-meteo",
    "fallback": false, "cached": false, "stale": false, "cache_age_seconds": 0,
    "latency_ms": 1366, "fetched_at": "2026-12-20T16:19:08+08:00",
    "expires_at": "2026-12-20T16:29:08+08:00", "refresh_after_seconds": 600,
    "attempts": [{ "source": "open-meteo", "ok": true, "latency_ms": 1360 }]
  }
}
```

字段说明：

- `days[].precip_prob`、`days[].uv_index`、`summary.stats.max_uv` 为 `-1` 表示上游未提供；`summary.stats.max_precip_prob` 为 `-1` 时同理。
- `days[].icon`：`sunny / clear-night / partly-cloudy / partly-cloudy-night / cloudy / fog / drizzle / rain / heavy-rain / snow / thunder`。
- `summary.alerts[].level`：`severe / warning / watch / info`；`official=true` 表示来自上游的官方预警（目前 OpenWeatherMap 适配器会透传），其余为根据预报数据自动识别的提示，页面注明「非官方预警」。
- `meta`：`fallback` 是否发生了回退；`stale` 是否为过期缓存；`cached` 是否命中缓存；`attempts` 本次请求的适配器尝试记录。

### `GET /api/v1/cities`

返回默认城市与内置城市列表（24 个，含 ID、名称、省份、经纬度、时区）。

### `GET /api/v1/sources`

返回当前生效数据源、默认数据源、回退开关与回退链、缓存 TTL，以及全部适配器的描述、`configured / available / active`、能力列表、`config_hint` 和最近健康状态。

### `GET /api/v1/settings`

返回网页「数据源设置」所需的全部信息：`active_source`、`default_source`、`fallback_enabled`、`fallback_chain`、`cache_ttl_seconds`、`persistent`、`settings_file`、`sources`（同 `/sources` 的适配器列表与健康状态）以及 `fields`（可编辑字段）。`sources` 仍包含内部的 `mock` 兜底项，网页设置面板会将其过滤，不展示为可选数据源。

`fields[]` 结构：

```json
{
  "source": "qweather", "key": "api_key", "flat_key": "qweather.api_key",
  "label": "API Key", "type": "password", "value": "",
  "placeholder": "请输入和风天气 API Key", "required": true,
  "secret": true, "has_value": true, "help": "在和风天气控制台创建项目后获取；留空保持不变。"
}
```

密钥字段（`open-meteo.api_key`、`qweather.api_key`、`openweathermap.api_key`）的 `value` 永远为空，只用 `has_value` 表示是否已保存。

### `PUT /api/v1/settings`

保存数据源配置并立即生效。仅允许同源浏览器请求（带 `Origin` 时必须与请求 `Host` 一致），避免其他网站跨站修改本地配置。

```json
{
  "active_source": "qweather",
  "fallback_enabled": true,
  "fields": {
    "qweather.api_key": "your-key",
    "qweather.api_host": "https://xxxx.re.qweatherapi.com",
    "open-meteo.base_url": "https://api.open-meteo.com/v1"
  },
  "clear_secrets": []
}
```

- `active_source`：保存后生效的数据源；省略时保持当前值。
- `fields`：按 `flat_key` 提交。非密钥字段始终按提交值保存（API 地址留空会恢复默认地址）；密钥字段留空或省略表示保持原值，填写新值则替换。
- `clear_secrets`：要清除的密钥字段列表，例如 `["qweather.api_key"]`。
- `fallback_enabled`：可选，保存自动故障转移开关。
- 校验失败返回 `400`（未知字段、非法地址等）或 `409 source_not_configured`（所选数据源缺少必填项）；写入文件失败返回 `500 settings_save_failed` 并回滚内存配置。
- 成功返回 `{"message":"设置已保存并生效","settings":{...}}`，`settings` 与 `GET /api/v1/settings` 相同，绝不包含密钥明文。

```bash
# 配置并启用和风天气
curl -X PUT http://localhost:8080/api/v1/settings \
  -H 'Content-Type: application/json' \
  -d '{"active_source":"qweather","fields":{"qweather.api_key":"你的Key","qweather.api_host":"https://xxxx.re.qweatherapi.com"}}'

# 切回演示数据并清除已保存的和风 Key
curl -X PUT http://localhost:8080/api/v1/settings \
  -H 'Content-Type: application/json' \
  -d '{"active_source":"mock","clear_secrets":["qweather.api_key"],"fields":{}}'
```

### `PUT /api/v1/source`

请求体：`{"source":"mock"}`。快速切换当前生效数据源（仅内存，不写设置文件）；未知 ID 返回 `400 unknown_source`，未配置返回 `409 source_not_configured`（`details.config_hint` 给出所需配置）。

### `GET /api/v1/health`

返回服务状态、版本、运行时长、当前生效数据源、回退链与缓存 TTL，供容器健康检查与探活使用。

### 状态码

| 状态码 | 场景 |
|---|---|
| `200` | 成功 |
| `204` | CORS 预检 |
| `400` | 参数 / JSON / 未知数据源错误（`invalid_location`、`invalid_days`、`unknown_source`、`invalid_json`、`unknown_field`、`invalid_field` 等） |
| `403` | 跨源修改设置被拒绝（`cross_origin_forbidden`） |
| `404` | 未知 API 路径（`not_found`） |
| `409` | 数据源未配置（`source_not_configured`） |
| `500` | 设置写入配置文件失败并已回滚（`settings_save_failed`） |
| `502` | 所有数据源均失败且无可用缓存（`upstream_unavailable`） |
| `504` | 上游请求超时（`upstream_timeout`） |

跨域：`/api/*` 按 `CORS_ALLOWED_ORIGINS` 返回 `Access-Control-Allow-Origin / Methods / Headers`；静态页面不返回 CORS 头。`PUT /api/v1/settings` 额外校验 `Origin` 与 `Host` 同源。API Key 仅保存在服务端设置文件/环境变量中，不会通过接口回显；错误信息与访问日志不会输出完整请求 URL，避免 Key 经查询串泄露。

---

## 架构

```text
浏览器（原生 JS + 内嵌 SVG，无外部资源）
        │  GET /api/v1/weather · GET/PUT /api/v1/settings · GET /api/v1/sources · GET /api/v1/cities
        ▼
internal/httpapi  ── 路由 / 参数校验 / CORS / 安全头 / 访问日志 / 静态资源（go:embed）
        │
internal/weather.Service
        ├─ 当前生效数据源（运行时可切换，配置变更后重建适配器并清空缓存）
        ├─ 内存缓存（TTL，支持强制刷新与过期兜底）
        ├─ 回退链与健康快照
        ├─ internal/settings.Store → /app/data/settings.json（宿主机 ./data 绑定挂载持久化）
        │
        ├─ Adapter.Fetch(ctx, ForecastRequest) → RawForecast
        │     ├─ OpenMeteoAdapter       GET {OPEN_METEO_BASE_URL}/forecast
        │     ├─ QWeatherAdapter        GET {QWEATHER_API_HOST}/v7/weather/7d + /now
        │     ├─ OpenWeatherAdapter     GET {OPENWEATHERMAP_BASE_URL}/onecall
        │     └─ MockAdapter            本地确定性生成（无网络）
        │
        └─ Enrich() → 图标 / 风向风力 / 紫外线等级 / 穿衣防晒建议 / 周统计 / 节奏文案 / 风险提示
```

```text
.
├── cmd/server/main.go              # 入口：配置、加载持久化设置、HTTP 服务与优雅退出
├── internal/
│   ├── catalog/cities.go           # 内置城市目录与自定义坐标校验
│   ├── config/                     # 环境变量配置 + 网页设置覆盖（config.go / overrides.go）
│   ├── settings/store.go           # 数据源设置文件读写（0600 权限、原子替换）
│   ├── httpapi/server.go           # REST API + 设置接口 + 静态资源 + 中间件
│   ├── model/model.go              # 统一天气模型与 API 响应结构
│   └── weather/
│       ├── adapters.go             # Adapter 接口、HTTP/JSON/时间工具
│       ├── settings.go             # 适配器工厂、设置字段视图与运行时校验
│       ├── adapter_openmeteo.go    # Open-Meteo 适配器
│       ├── adapter_qweather.go     # 和风天气适配器
│       ├── adapter_openweathermap.go # OpenWeatherMap 适配器
│       ├── adapter_mock.go         # 离线演示适配器
│       ├── derive.go               # 派生字段、周统计、文案、建议与风险识别
│       └── service.go              # 缓存、切换、回退、健康状态、运行时重建
├── web/
│   ├── embed.go                    # go:embed index.html assets
│   ├── index.html                  # 大屏页面与 SVG 图标精灵
│   └── assets/{styles.css,app.js}  # 样式与交互（原生实现）
├── Dockerfile                      # 多阶段构建，单容器运行
├── docker-compose.yml
├── .env.example
├── Makefile
└── README.md
```

---

## 设计规范与无障碍

前端样式统一由 `web/assets/styles.css` 顶部的设计令牌驱动，色值、字阶、圆角、间距与焦点样式集中定义；v3 界面按「冷灰画布 + 白卡片 + 单一蓝色强调色」重做，页内不再使用第二套配色。

### 设计令牌

| 类别 | 令牌 | 说明 |
|---|---|---|
| 文字 | `--ink #0e1b2c` / `--ink-2 #33465b` / `--muted #5a6b7e` | 三级文字，白底对比度 17.3 / 9.7 / 5.47；`--muted` 在画布 `#f4f6f9` 上 5.05 |
| 主色 | `--accent #1a5fd0`、`--accent-2 #144fb3`、`--accent-soft #eef4ff`、`--accent-line #c8dafb` | 全站唯一强调色，用于按钮、选中态、链接与提示 |
| 语义色 | `--warm #c2410c`、`--cool #1a6aa8`、`--amber #8a5a0b`、`--gold #8a5f0d`、`--green #1f7a53` | 高温/低温/紫外线/状态，白底 ≥ 5.1:1 |
| 反馈 | `--ok-*`、`--warn-*`、`--danger-*`、`--demo-*`（ink / bg / line） | 徽标、标签、提示条的文字/底色/描边成组定义 |
| 表面 | `--bg #f4f6f9`、`--surface #fff`、`--surface-2 #f8fafc`、`--surface-hover #f2f5f9`、`--line #e7ebf1`、`--line-soft #eef1f6`、`--control-border #7d8ea3` | 控件边框满足 1.4.11 非文本对比 |
| 字阶 | `--fs-1 12px` → `--fs-7 22px`（12/13/14/16/18/20/22）+ `--fs-display 84px`（≤560px 降为 64px） | 最小 12px，展示级仅用于今日温度 |
| 圆角 | `--r-xs 6px`、`--r-sm 10px`、`--r-md 14px`、`--r-lg 18px`、`--r-xl 24px`、`--r-pill 999px` | 徽标 / 控件 / 内嵌卡片 / 提示条 / 卡片 / 胶囊 |
| 间距与尺寸 | `--s-1 4px` … `--s-6 24px`、`--gap 18px`、`--pad-x 24px`、`--col 1040px`、`--uv-badge-w 82px` | 4px 网格，内容区居中窄栏；紫外线徽标统一宽度（窄视口受列宽上限约束） |
| 字体与焦点 | `--font` / `--num` 系统字体栈；`--focus-ring: 0 0 0 2px #fff, 0 0 0 4px var(--accent)` | 无外部字体请求；所有可交互元素共用同一焦点环 |
| 阴影 | `--shadow-card`、`--shadow-pop` | 单层浅阴影，不做叠层浮夸效果 |

### 无障碍实现

- **WCAG AA 对比度**：正文、次级说明、温度、紫外线等级、图表坐标轴、输入占位符与页脚全部 ≥ 4.5:1；实测 1920 桌面端 191 个文本节点、抽屉展开 228 个、390 手机端 196 个，最小对比度 4.69:1，无低于 4.5:1 的节点。
- **键盘可达**：未来 7 天卡片为 `ul > li > button[aria-pressed]`；详情表为 `role="grid"`，行可聚焦、Enter / 空格选中；数据源抽屉打开时背景 `#screen` 设为 `inert`，Tab 在抽屉内循环，Esc 关闭并把焦点还给触发按钮。
- **语义与反馈**：图表 `role="img"` 的 `aria-label` 由数据动态生成（最高/最低温、降水峰值及日期），并通过 `aria-describedby` 关联详情表；加载遮罩为 `role="status"` 且 `#screen` 设置 `aria-busy`；错误遮罩为 `role="alertdialog"` 并自动聚焦「重新加载」；抽屉为 `role="dialog" aria-modal="true"`。
- **触控与动效**：≤820px 时按钮/图标/胶囊均为 44px 高；`prefers-reduced-motion` 下关闭所有动画与图表描线；390px 手机端无横向溢出。
- **自动化检查**：axe-core 4.14.1（WCAG 2.0/2.1/2.2 A+AA + best-practice）在主页面、抽屉、390 手机端均为 0 violations；`go test ./...`、`go vet ./...` 通过。

---

## 开发与测试

```bash
go test -timeout 90s ./...   # 单元测试 + HTTP API 测试
go vet ./...
make build                   # 生成 bin/weather-bigscreen
make docker-up               # docker compose up -d --build
```

测试覆盖：

- 天气代码 / 图标 / 蒲福风级 / 紫外线等级映射，`Enrich` 与周统计、文案、建议、风险提示；
- Open-Meteo、OpenWeatherMap、和风天气的请求参数、字段归一化、空值处理、错误映射与 API Key 不泄露；
- 缓存命中 / 过期 / 强制刷新、回退、回退缓存、过期缓存兜底、运行时切换、回退关闭、上下文取消；
- 运行时重建适配器（`Reconfigure`）、设置字段校验、设置文件读写与权限、密钥清除与保留；
- REST API 参数校验、错误结构、CORS、安全头、静态资源、数据源切换、`GET/PUT /api/v1/settings`（含密钥不回显、跨源拒绝、持久化）与 502 尝试明细；
- 配置加载、设置覆盖与城市目录。

---

## 已知边界与说明

- **OpenWeatherMap** 使用 One Call 3.0，需要在控制台开通对应订阅；免费 2.5 版 Key 调用会返回 `401`，此时会自动回退（若启用回退）。其 `alerts` 会作为官方预警优先展示。
- **和风天气** 需要 API Key 与账号专属 API Host；7 天接口不提供降水概率，前端显示 `—`，图表不绘制该日降水柱，风险提示改用降水量与天气现象判断。
- **Open-Meteo** 免费层面向非商业用途；商业使用请遵守其条款并填写 API Key。
- **设置文件与密钥**：网页保存的 API Key 以明文存放在 `WEATHER_SETTINGS_FILE`（默认 `/app/data/settings.json`，权限 0600；GHCR 部署时位于宿主机 `./data`，本地构建用的 `docker-compose.yml` 则位于 Docker 命名卷 `weather-data` 中）。请保护好宿主机目录与 Docker 卷的访问权限；`GET /api/v1/settings` 与页面永远不会返回密钥明文。
- **官方预警**：仅当上游适配器提供预警数据时才会出现并标记「官方」；其余「风险提示」由预报数据自动识别，不构成官方气象预警，请以当地气象台发布为准。
- **演示数据**：`mock` 适配器按城市纬度、季节与日期确定性生成数据，用于断网演示与界面调试，不代表真实天气预报。
- 通过网页 `PUT /api/v1/settings` 保存的数据源选择与配置会持久化并在重启后恢复；仅通过 `PUT /api/v1/source` 的快速切换不写文件，重启后以持久化设置为准。
- 天气预报存在不确定性，页面与 API 数据仅供出行参考。
