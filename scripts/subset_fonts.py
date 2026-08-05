"""下载并子集化 Noto Sans SC（无衬线）和 Sarasa Mono SC（等宽）字体。

Apple 风格 UI 使用无衬线字体（SF Pro）。Noto Sans SC 是无衬线中文字体，
但 Google Fonts 上的主版本是 variable font，Fyne 的 go-text/typesetting 解析器无法处理。
本脚本从 GitHub notofonts/noto-cjk 仓库下载静态 OTF 版本的 Noto Sans SC，
然后通过 pyftsubset 做子集化以减小体积。

输出文件覆盖 internal/ui/assets/fonts/ 下的字体文件。
"""
import subprocess
import sys
import urllib.request
from pathlib import Path

from fontTools.ttLib import TTFont

FONT_DIR = Path(__file__).parent.parent / "internal" / "ui" / "assets" / "fonts"

# 静态 Noto Sans SC（OTF 格式，CFF 轮廓，非 variable）
NOTO_SANS_SC_URL = "https://github.com/notofonts/noto-cjk/raw/main/Sans/SubsetOTF/SC/NotoSansSC-Regular.otf"


def build_charset_file(path: Path) -> None:
    """构造保留字符集合文件。"""
    chars = set()
    # ASCII 可见字符
    for cp in range(0x20, 0x7F):
        chars.add(chr(cp))
    # 中文标点
    for cp in range(0x3000, 0x3040):
        chars.add(chr(cp))
    # 全角符号
    for cp in range(0xFF00, 0xFFF0):
        chars.add(chr(cp))
    # 箭头
    for cp in range(0x2190, 0x21FF):
        chars.add(chr(cp))
    # 几何符号
    for cp in range(0x25A0, 0x2600):
        chars.add(chr(cp))
    # 杂项符号（含 ★）
    for cp in range(0x2600, 0x2700):
        chars.add(chr(cp))
    # CJK 常用汉字范围（覆盖 GB2312 一级二级）
    for cp in range(0x4E00, 0x62FF + 1):
        chars.add(chr(cp))
    # CJK 兼容表意文字
    for cp in range(0xF900, 0xFAFF + 1):
        chars.add(chr(cp))
    # 应用界面实际用到的字（确保覆盖）
    extra_chars = (
        "密码库登录验证身份轻量级安全连接你的位完成加载私钥已就绪运行中刷新锁定解锁注销"
        "记住授权允许的密钥环境变量复制公钥指纹私钥更多操作签名请求类型命名空间请核对以"
        "上信息后选择或拒绝正在读取应用状态没有到当前账户窗口主菜单系统托盘退出关于版本"
        "使用其他地址邮箱服务器主发送邮箱验证码中正在加载键成功失败返回输入重新认证加载"
        "私钥前会拒绝启用本期间签名授权控制本次运行期间签名授权服务路径默认命名管道版本"
        "号构建打包开发测试清理产物依赖格式化代码静态检查现代化写法打印当前构建版本号启"
        "动模式重新生成绑定前端项目构建前端开发服务器安装前端依赖桌面应用当前平台所有平"
        "台清理构建产物下载并整理模块依赖运行已构建程序本应用作为常驻托盘辅助主窗口不提"
        "供全屏设计内嵌字形解决缺少中文时出现豆腐块问题配色字号体系对齐亮白主题整体调"
        "小正文标题副标题说明避免登录后页面过大尺寸调整为取消作为辅助窗口改为圆角矩形"
        "边框容器新增徽章分隔线小节标签提示横幅等组件卡片居中表单底部提示二步验证页增"
        "加账户信息行顶部状态徽章布局保留快捷菜单实际用到的字符覆盖应用界面所需资源位"
        "于静态非衬线解决衬线选择理由标注固定作托盘辅助窗口在缺少中文时出现豆腐块问题"
        "实际为静态常规字重作为正文与标题字形来源选用衬线以兼容当前依赖解析器等距更纱"
        "黑体指纹等宽对齐界面与采用配色体系端设计主色调为保证其他字符所有平台一致渲染"
        "包内嵌以下资源实际为常规字重正文与标题字形来源选用非衬线以兼容当前依赖解析器"
        "等距更纱黑体指纹等宽对齐界面与采用配色体系端设计主色调为保证其他字符所有平台"
        "一致渲染包内嵌以下资源衬线风格纯黑体主调主色圆角矩形边框容器底部状态布局"
    )
    for c in extra_chars:
        chars.add(c)
    path.write_text("".join(sorted(chars)), encoding="utf-8")


def download(url: str, dst: Path) -> None:
    """下载文件。"""
    if dst.exists() and dst.stat().st_size > 0:
        print(f"已存在，跳过下载: {dst}")
        return
    print(f"下载 {url}")
    req = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"})
    with urllib.request.urlopen(req, timeout=120) as resp, open(dst, "wb") as f:
        f.write(resp.read())
    print(f"  保存到 {dst}, 大小 {dst.stat().st_size / 1024 / 1024:.1f}MB")


def subset_font(src: Path, dst: Path, charset_file: Path) -> None:
    """通过 pyftsubset CLI 对单个字体做子集化。"""
    cmd = [
        "pyftsubset",
        str(src),
        f"--text-file={charset_file}",
        f"--output-file={dst}",
        "--no-hinting",
        "--desubroutinize",
        "--drop-tables+=DSIG,MVAR,cvt,prep,fpgm,STAT,VORG",
        "--recalc-bounds",
        "--recalc-timestamp",
    ]
    result = subprocess.run(cmd, capture_output=True, text=True)
    if result.returncode != 0:
        print(f"pyftsubset 失败: {result.stderr}", file=sys.stderr)
        sys.exit(result.returncode)
    src_size = src.stat().st_size / 1024
    dst_size = dst.stat().st_size / 1024
    print(f"子集化 {src.name}: {src_size:.0f}KB -> {dst.name}: {dst_size:.0f}KB")


def main() -> None:
    charset_file = Path("/tmp/font_charset.txt")
    build_charset_file(charset_file)
    charset_size = charset_file.stat().st_size
    print(f"保留字符集大小: {charset_size} 字节")

    # 备份目录
    backup_dir = Path("/tmp/font_backup")
    backup_dir.mkdir(exist_ok=True)

    # === 1. 处理 Noto Sans SC（无衬线正文） ===
    noto_static_path = backup_dir / "NotoSansSC-Regular.otf"
    download(NOTO_SANS_SC_URL, noto_static_path)

    # 验证下载的字体
    font = TTFont(str(noto_static_path), lazy=False)
    if "fvar" in font:
        print("警告：下载的字体是 variable font", file=sys.stderr)
    del font

    # 子集化到目标位置（输出为 ttf 格式以便 Fyne 加载）
    noto_dst = FONT_DIR / "NotoSansSC-Regular.ttf"
    subset_font(noto_static_path, noto_dst, charset_file)

    # === 2. 处理 Sarasa Mono SC（等宽） ===
    sarasa_src = FONT_DIR / "SarasaMonoSC-Regular.ttf"
    sarasa_backup = backup_dir / sarasa_src.name
    if not sarasa_backup.exists():
        sarasa_backup.write_bytes(sarasa_src.read_bytes())
    # 检查 Sarasa 是否是 variable
    sarasa_font = TTFont(str(sarasa_backup), lazy=False)
    if "fvar" in sarasa_font:
        # 是 variable，需要实例化
        from fontTools.varLib.instancer import instantiateVariableFont
        sarasa_static = backup_dir / "SarasaMonoSC-Static.ttf"
        instantiateVariableFont(sarasa_font, {"wght": 400})
        sarasa_font.save(str(sarasa_static))
        del sarasa_font
        subset_font(sarasa_static, sarasa_src, charset_file)
    else:
        del sarasa_font
        subset_font(sarasa_backup, sarasa_src, charset_file)


if __name__ == "__main__":
    main()
