"""Rasterize the House Reviewer SVG mark into the PNG sizes used by browsers and PWAs."""

from pathlib import Path

from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "frontend" / "icons"

PAPER = (243, 237, 227, 255)
INK = (28, 25, 21, 255)
COPPER = (184, 90, 50, 255)
STAMP = (143, 45, 34, 255)


def draw_house(draw: ImageDraw.ImageDraw, scale: float, ox: float, oy: float) -> None:
    def p(x: float, y: float) -> tuple[float, float]:
        return (ox + x * scale, oy + y * scale)

    def box(x: float, y: float, w: float, h: float) -> list[float]:
        x1, y1 = p(x, y)
        x2, y2 = p(x + w, y + h)
        return [x1, y1, x2, y2]

    draw.polygon(
        [p(256, 78), p(438, 214), p(392, 214), p(392, 404), p(120, 404), p(120, 214), p(74, 214)],
        fill=INK,
    )
    draw.polygon(
        [p(256, 108), p(404, 218), p(364, 214), p(148, 214), p(108, 218)],
        fill=COPPER,
    )
    draw.rectangle(box(214, 268, 84, 136), fill=PAPER)
    cx, cy = p(276, 338)
    r = 7 * scale
    draw.ellipse([cx - r, cy - r, cx + r, cy + r], fill=COPPER)
    draw.rectangle(box(156, 248, 46, 46), fill=PAPER)
    draw.rectangle(box(310, 248, 46, 46), fill=PAPER)

    sx, sy = p(392, 392)
    sr = 46 * scale
    sw = max(2, int(round(10 * scale)))
    draw.ellipse([sx - sr, sy - sr, sx + sr, sy + sr], fill=PAPER, outline=STAMP, width=sw)
    draw.line([p(374, 394), p(388, 408), p(414, 376)], fill=STAMP, width=sw, joint="curve")


def render(size: int, maskable: bool = False) -> Image.Image:
    img = Image.new("RGBA", (size, size), PAPER)
    draw = ImageDraw.Draw(img)

    if maskable:
        scale = (size / 512) * 0.72
        ox = (size - 512 * scale) / 2
        oy = (size - 512 * scale) / 2
    else:
        scale = size / 512
        ox = 0
        oy = 0
    draw_house(draw, scale, ox, oy)
    return img


def main() -> None:
    OUT.mkdir(parents=True, exist_ok=True)
    render(32).save(OUT / "favicon-32.png")
    render(180).save(OUT / "apple-touch-icon.png")
    render(192).save(OUT / "icon-192.png")
    render(512).save(OUT / "icon-512.png")
    render(512, maskable=True).save(OUT / "icon-512-maskable.png")
    print("exported icons to", OUT)


if __name__ == "__main__":
    main()
