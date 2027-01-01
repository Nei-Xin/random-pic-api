# Random Pic API

[![Docker 构建](https://github.com/Nei-Xin/random-pic-api/actions/workflows/docker-publish.yml/badge.svg)](https://github.com/Nei-Xin/random-pic-api/actions/workflows/docker-publish.yml)
[![Docker Pulls](https://img.shields.io/docker/pulls/neixin/random-pic-api)](https://hub.docker.com/r/neixin/random-pic-api)
[![License](https://img.shields.io/github/license/Nei-Xin/random-pic-api)](LICENSE)

用 Go 标准库实现的随机图片 API。服务直接从本地目录选图，无需数据库或图片清单，可以通过 Docker 部署，也可以直接运行编译好的二进制文件。

横图和竖图分别存放在两个目录里。同一个地址可以根据访问设备返回不同方向的图片，也可以通过 `/pc/` 和 `/mobile/` 固定方向。

## 为什么从 PHP 迁移到 Go

这次决定用 Go 重写，主要是因为我担心 PHP 运行时频繁曝出安全漏洞。随机图片 API 部署后往往一跑就是很久，平时也很少需要改动。如果没能及时跟上安全更新，服务就可能一直带着已知漏洞暴露在公网。

[2026 年 10 月](https://github.com/Nei-Xin/random-pic-api/commit/22ceae0)，我就曾为了修复两个 PHP 漏洞更新项目的基础镜像。考虑到选图和返回图片这些功能用 Go 标准库就能实现，我决定去掉对 PHP 环境的依赖，把整个服务编译成一个可执行文件。

## 接口与在线演示

| 接口 | 选图方式 | 在线演示 |
| --- | --- | --- |
| `GET /` | 根据 User-Agent 判断设备，移动设备用竖图，其他设备用横图 | [自动选择](https://api.neix.in/random) |
| `GET /pc/` | 从 `landscape/` 随机选一张横图 | [随机横图](https://api.neix.in/random/pc) |
| `GET /mobile/` | 从 `portrait/` 随机选一张竖图 | [随机竖图](https://api.neix.in/random/mobile) |

<p align="center">
  <a href="https://api.neix.in/random/pc"><img src="https://api.neix.in/random/pc/?type=img" alt="随机横图预览" width="71%" align="middle"></a>
  <a href="https://api.neix.in/random/mobile"><img src="https://api.neix.in/random/mobile/?type=img" alt="随机竖图预览" width="25%" align="middle"></a>
</p>

GitHub 可能会缓存上面的图片。点击任意一张进入在线演示，刷新演示页即可重新选图。

在网页中引用图片时，加上 `?type=img` 可以直接获取图片文件。

```html
<img src="https://api.neix.in/random/?type=img" alt="随机图片">
```

三个接口都支持以下可选参数。

- `type=img` 直接返回图片。省略时，仅当请求头 `Accept` 包含 `text/html` 才返回预览页。
- `file` 指定当前图片目录下的相对路径，省略时随机选图。例如 `/pc/?type=img&file=nature%2Flake.jpg` 对应 `landscape/nature/lake.jpg`。

图片接口支持 `GET` 和 `HEAD`。预览页不缓存，图片默认允许缓存 1 小时，支持 `ETag` 和 `Last-Modified`。指定文件不存在时返回 404，所选目录没有可用图片时返回 503。

## 图片目录

每次请求只扫描选中的目录及其子目录。增删图片后，下次请求就会生效，无需重启服务。

- **图片格式** 支持 WebP、JPG、JPEG、PNG 和 GIF，扩展名不区分大小写。
- **目录结构** 支持多级子目录，按相对路径区分同名文件，扫描时跳过符号链接。
- **图片方向** 由存放目录决定。服务直接返回原图，不裁剪或转码。

使用仓库自带的 [Docker Compose 配置](docker-compose.yml) 时，图片按以下方式挂载。

| 本地目录 | 容器内目录 | 用途 |
| --- | --- | --- |
| `photos/landscape/` | `/var/www/html/landscape/` | 横图 |
| `photos/portrait/` | `/var/www/html/portrait/` | 竖图 |

<details>
<summary>可选工具 · 批量分类并转换为 WebP</summary>

[classify.py](classify.py) 可以在导入图库前按尺寸整理图片。宽度大于高度的图片归入横图目录，其余归入竖图目录，包括正方形图片。

修改脚本末尾的输入目录 `input_folder` 和输出目录 `output_folder_landscape`、`output_folder_portrait`，确认目录存在后运行以下命令。

```bash
python3 -m pip install Pillow
python3 classify.py
```

脚本只处理输入目录第一层、扩展名为小写 `.jpg`、`.jpeg` 或 `.png` 的文件。转换后同名文件会相互覆盖，例如同一输出目录下的 `lake.jpg` 和 `lake.png` 都会生成 `lake.webp`。

</details>

## 部署

### Docker Compose

仓库包含示例图片，安装 Git、Docker 和 Docker Compose 后即可从源码构建并启动。

```bash
git clone https://github.com/Nei-Xin/random-pic-api.git
cd random-pic-api
docker compose up -d --build
```

启动后打开 [http://localhost:8080/](http://localhost:8080/) 预览图片。`/healthz` 只检查服务是否响应，验证图库时可以再请求一张横图。

```bash
curl -f http://localhost:8080/healthz
curl -f 'http://localhost:8080/pc/?type=img' -o random-image
```

### Docker Hub

[neixin/random-pic-api](https://hub.docker.com/r/neixin/random-pic-api) 提供 `linux/amd64` 和 `linux/arm64` 镜像。使用现成镜像时，只需准备 `compose.yaml` 和自己的图库。

```yaml
services:
  random-api:
    image: neixin/random-pic-api:latest
    restart: unless-stopped
    ports:
      - "8080:80"
    volumes:
      - ./photos/portrait:/var/www/html/portrait:ro
      - ./photos/landscape:/var/www/html/landscape:ro
    read_only: true
    security_opt:
      - no-new-privileges:true
```

在 `compose.yaml` 同级目录下创建 `photos/landscape/` 和 `photos/portrait/`，各放入至少一张图片，然后运行 `docker compose up -d`。

已有图库可以直接修改 `volumes` 中的本地路径。容器以 UID/GID `65532:65532` 运行，请确保该用户能进入各级图片目录并读取文件。

### 直接运行 Go 服务

使用 Go 1.25 或更新版本，在仓库根目录编译并启动。

```bash
go build -o random-pic-api .
./random-pic-api -listen 127.0.0.1:8080 -root ./photos
```

`-listen` 默认是 `:8080`，`-root` 默认是 `./photos`，指向包含 `landscape/` 和 `portrait/` 的上级目录。预览页已嵌入程序，部署时只需二进制文件和图库。

## 从旧版升级

原有的图片目录、请求参数和图片直链可以继续使用。`/index.php`、`/pc/index.php` 和 `/mobile/index.php` 也由 Go 直接处理。

- **Docker** 保留原来的 `8080:80` 映射和两个只读挂载。升级前检查图库权限。使用仓库源码时，同步代码后运行 `docker compose up -d --build`。使用 Docker Hub 时，等新版镜像发布后运行 `docker compose pull` 和 `docker compose up -d`。
- **Nginx + PHP-FPM** 需要启动 Go 服务，将原 API 路径反向代理到 Go 的监听地址。原来放在站点根目录下的图库可以通过 `-root` 指向，建议将程序放在网站公开目录之外。仅能运行 PHP 的主机无法运行新版。旧版源码见 [708ae46](https://github.com/Nei-Xin/random-pic-api/tree/708ae46c9f644756ac80102a1d692cd37178b0cd)。

## 开发与测试

```bash
go vet ./...
go test -race ./...
```

---

[MIT 许可证](LICENSE) · [更新记录](https://github.com/Nei-Xin/random-pic-api/commits/main/) · [作者博客「旅途之庭 - Arkie」](https://blog.gckjoy.com/)

[![Star History Chart](https://api.star-history.com/svg?repos=Nei-Xin/random-pic-api&type=Date)](https://www.star-history.com/#Nei-Xin/random-pic-api&Date)
