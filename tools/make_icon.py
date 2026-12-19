"""生成 DST Sync 应用图标（多尺寸 ICO 与 PNG 预览）

图标沿用窗口左上角品牌标识：深青夜色底、薄荷色与琥珀色山峰、暖色月点
用法：python tools/make_icon.py
输出：assets/dst-sync.ico 与 assets/icon.png
"""

from __future__ import annotations

import io
import struct
from pathlib import Path

from PIL import Image, ImageDraw, ImageFilter

SIZES = [16, 20, 24, 32, 40, 48, 64, 128, 256]
ROOT = Path(__file__).resolve().parent.parent
ASSETS = ROOT / "assets"


def mix(a: tuple[int, int, int], b: tuple[int, int, int], t: float) -> tuple[int, int, int]:
    t = max(0.0, min(1.0, t))
    return tuple(int(round(x * (1 - t) + y * t)) for x, y in zip(a, b))


def render(size: int) -> Image.Image:
    """按目标尺寸直接矢量绘制并超采样，避免小尺寸细节糊成一团"""
    ss = 8 if size <= 64 else 4
    w = size * ss

    def xy(x: float, y: float) -> tuple[float, float]:
        return (x * w, y * w)

    def poly(draw: ImageDraw.ImageDraw, pts: list[tuple[float, float]], color: tuple[int, ...]) -> None:
        draw.polygon([xy(x, y) for x, y in pts], fill=color)

    # 夜色底：顶部偏青，底部偏深，与主界面夜景保持一致
    grad = Image.new("RGB", (1, w))
    gpx = grad.load()
    top, bottom = (0x1d, 0x5a, 0x60), (0x0d, 0x2a, 0x3a)
    for y in range(w):
        gpx[0, y] = mix(top, bottom, y / max(1, w - 1))
    img = grad.resize((w, w), Image.Resampling.NEAREST).convert("RGBA")

    # 月点柔光与底部篝火暖光
    glow = Image.new("RGBA", (w, w), (0, 0, 0, 0))
    gd = ImageDraw.Draw(glow)
    gd.ellipse([xy(0.48, 0.08)[0], xy(0.48, 0.08)[1], xy(0.86, 0.46)[0], xy(0.86, 0.46)[1]], fill=(255, 205, 120, 110))
    gd.ellipse([xy(0.34, 0.58)[0], xy(0.34, 0.58)[1], xy(0.92, 0.95)[0], xy(0.92, 0.95)[1]], fill=(224, 128, 62, 52))
    gd.ellipse([xy(0.05, 0.05)[0], xy(0.05, 0.05)[1], xy(0.55, 0.50)[0], xy(0.55, 0.50)[1]], fill=(120, 220, 196, 38))
    glow = glow.filter(ImageFilter.GaussianBlur(w * 0.07))
    img = Image.alpha_composite(img, glow)

    layer = Image.new("RGBA", (w, w), (0, 0, 0, 0))
    d = ImageDraw.Draw(layer)

    # 星点只在大尺寸保留，小尺寸直接省略以保持轮廓干净
    if size >= 32:
        for sx, sy, sr, sa in [
            (0.215, 0.195, 0.012, 200),
            (0.315, 0.285, 0.009, 160),
            (0.165, 0.345, 0.008, 140),
            (0.445, 0.155, 0.010, 170),
            (0.285, 0.145, 0.006, 130),
        ]:
            cx, cy = xy(sx, sy)
            r = sr * w
            d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(255, 244, 214, sa))

    # 左侧薄荷色山峰：亮面与暗面分开绘制，保持品牌标识的扁平感又有层次
    poly(d, [(0.125, 0.800), (0.375, 0.330), (0.375, 0.800)], (0xaa, 0xf0, 0xda, 255))
    poly(d, [(0.375, 0.330), (0.615, 0.800), (0.375, 0.800)], (0x70, 0xcd, 0xb3, 255))
    # 右侧琥珀色山峰压在薄荷山峰之上
    poly(d, [(0.360, 0.800), (0.640, 0.360), (0.640, 0.800)], (0xff, 0xd6, 0x8e, 255))
    poly(d, [(0.640, 0.360), (0.885, 0.800), (0.640, 0.800)], (0xe9, 0xa5, 0x4d, 255))
    # 底部中央的深色前景山脊，对应窗口品牌标识里的镂空三角
    poly(d, [(0.262, 0.802), (0.392, 0.592), (0.528, 0.802)], (0x12, 0x35, 0x44, 255))
    # 暖色月点
    cx, cy = xy(0.665, 0.268)
    r = 0.082 * w
    d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(0xff, 0xdc, 0x9a, 255))

    img = Image.alpha_composite(img, layer)

    # 圆角方形外轮廓，内部加一圈很淡的高光
    inner = 0.035 * w
    radius = 0.225 * w
    mask = Image.new("L", (w, w), 0)
    ImageDraw.Draw(mask).rounded_rectangle([inner, inner, w - inner, w - inner], radius=radius, fill=255)

    border = Image.new("RGBA", (w, w), (0, 0, 0, 0))
    bw = max(1, int(round(0.014 * w)))
    ImageDraw.Draw(border).rounded_rectangle([inner, inner, w - inner, w - inner], radius=radius, outline=(255, 255, 255, 42), width=bw)
    img = Image.alpha_composite(img, border)

    clipped = Image.new("RGBA", (w, w), (0, 0, 0, 0))
    clipped.paste(img, (0, 0), mask)
    return clipped.resize((size, size), Image.Resampling.LANCZOS)


def encode_bmp(img: Image.Image) -> bytes:
    """编码 32 位 BMP 图标帧，兼容所有 Windows 图标加载路径"""
    w, h = img.size
    rgba = img.convert("RGBA")
    px = rgba.load()
    xor = bytearray(w * h * 4)
    i = 0
    for y in range(h - 1, -1, -1):
        for x in range(w):
            r, g, b, a = px[x, y]
            xor[i : i + 4] = bytes((b, g, r, a))
            i += 4
    row_bytes = ((w + 31) // 32) * 4
    mask = bytearray()
    for y in range(h - 1, -1, -1):
        row = bytearray(row_bytes)
        for x in range(w):
            if px[x, y][3] < 128:
                row[x // 8] |= 1 << (7 - x % 8)
        mask += row
    header = struct.pack("<IiiHHIIiiII", 40, w, h * 2, 1, 32, 0, len(xor) + len(mask), 0, 0, 0, 0)
    return bytes(header + xor + mask)


def encode_png(img: Image.Image) -> bytes:
    buf = io.BytesIO()
    img.save(buf, format="PNG", optimize=True)
    return buf.getvalue()


def write_ico(path: Path, frames: list[Image.Image]) -> None:
    entries: list[tuple[int, int, bytes]] = []
    for img in frames:
        w, h = img.size
        # 256 尺寸用 PNG 压缩，小尺寸用 32 位 BMP，兼容性最好
        data = encode_png(img) if w >= 256 else encode_bmp(img)
        entries.append((w, h, data))
    offset = 6 + 16 * len(entries)
    directory = [struct.pack("<HHH", 0, 1, len(entries))]
    blobs: list[bytes] = []
    for w, h, data in entries:
        directory.append(struct.pack("<BBBBHHII", w if w < 256 else 0, h if h < 256 else 0, 0, 0, 1, 32, len(data), offset))
        blobs.append(data)
        offset += len(data)
    path.write_bytes(b"".join(directory) + b"".join(blobs))


def main() -> None:
    ASSETS.mkdir(parents=True, exist_ok=True)
    frames = [render(s) for s in SIZES]
    write_ico(ASSETS / "dst-sync.ico", frames)
    render(512).save(ASSETS / "icon.png", optimize=True)
    print(f"wrote {ASSETS / 'dst-sync.ico'} ({', '.join(str(s) for s in SIZES)})")
    print(f"wrote {ASSETS / 'icon.png'} (512)")


if __name__ == "__main__":
    main()
