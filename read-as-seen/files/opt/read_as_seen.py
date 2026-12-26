#!/usr/bin/env python3
"""read-as-seen: give an agent the words a person would see in a file, and nothing else.

A PDF carries two versions of its text: the page you look at and the text layer a
program reads. They don't have to agree. This compares them word by word.
"""
import argparse, csv, difflib, io, json, os, re, resource, subprocess, sys

DPI = 200
MIN_HEIGHT = 7        # px at 200 dpi, about 2.5 pt: smaller than anyone reads
MIN_CONTRAST = 45     # of 255, between the ink and the paper around it
MAX_PAGES = 40
SURE = 75             # tesseract confidence that settles a disagreement
LOOKALIKE = str.maketrans({"o": "0", "q": "0", "d": "0", "l": "1", "i": "1", "|": "1", "!": "1", "j": "1",
                           "s": "5", "$": "5", "z": "2", "b": "8", "g": "9", "€": "e", "£": "e"})


def norm(s):
    return re.sub(r"[^\w€£$]", "", s.casefold()).replace("_", "")


def same(layer, seen):
    """Is this the word on the page? OCR slips are fine in words, not in numbers."""
    a, b = norm(layer), norm(seen)
    if a == b or a.translate(LOOKALIKE) == b.translate(LOOKALIKE):
        return True
    if any(c.isdigit() for c in a + b):
        return False
    return difflib.SequenceMatcher(None, a, b).ratio() >= (0.6 if len(a) > 3 else 0.5)


def ocr(img, psm):
    """[(text, box, confidence)] from tesseract."""
    buf = io.BytesIO()
    img.save(buf, "PNG")
    p = subprocess.run(["tesseract", "stdin", "stdout", "--psm", str(psm), "--dpi", str(DPI), "tsv"],
                       input=buf.getvalue(), capture_output=True, env={**os.environ, "OMP_THREAD_LIMIT": "1"})
    if p.returncode:
        raise RuntimeError("tesseract: " + p.stderr.decode(errors="replace")[:200])
    out = []
    for r in csv.DictReader(io.StringIO(p.stdout.decode("utf8", "replace")), delimiter="\t", quoting=csv.QUOTE_NONE):
        t = (r.get("text") or "").strip()
        if t:
            x, y, w, h = (int(r[k]) for k in ("left", "top", "width", "height"))
            out.append((t, (x, y, x + w, y + h), float(r["conf"])))
    return out


def layer_words(page, scale, height):
    """[(text, box in pixels)] from the PDF's text layer."""
    tp = page.get_textpage()
    words, cur, box = [], "", None
    ox, oy, _, _ = page.get_cropbox()
    for i in range(tp.count_chars()):
        c = tp.get_text_range(i, 1)
        if not c or c.isspace() or c in "\u200b\ufeff\u00ad":
            if cur:
                words.append((cur, box))
            cur, box = "", None
            continue
        if c == "." and cur.endswith("..."):     # dot leaders in a table of contents
            continue
        l, b, r, t = tp.get_charbox(i)
        px = to_pixels(page, (l - ox, b - oy, r - ox, t - oy), scale, height)
        if box and (px[0] - box[2] > 1.2 * max(6, box[3] - box[1]) or abs(px[3] - box[3]) > 1.5 * max(6, box[3] - box[1])):
            words.append((cur, box))
            cur, box = "", None
        cur += c
        box = px if box is None else (min(box[0], px[0]), min(box[1], px[1]), max(box[2], px[2]), max(box[3], px[3]))
    if cur:
        words.append((cur, box))
    return words


def to_pixels(page, b, scale, height):
    l, bo, r, t = b
    rot = page.get_rotation() % 360
    w, h = page.get_size()                      # as displayed
    if rot == 0:   pts = (l, h - t, r, h - bo)
    elif rot == 90:  pts = (bo, l, t, r)
    elif rot == 180: pts = (w - r, bo, w - l, t)
    else:            pts = (w - t, h - r, w - bo, h - l)
    return tuple(p * scale for p in pts)


def contrast(gray, box):
    """How far the ink stands out from the paper, 0..255. Stays inside the word: a neighbouring line is not its ink."""
    trim = .18 * (box[3] - box[1])
    x0, y0, x1, y1 = max(0, int(box[0])), max(0, round(box[1] + trim)), min(gray.width, int(box[2]) + 1), min(gray.height, round(box[3] - trim) + 1)
    if x1 - x0 < 1 or y1 - y0 < 1:
        return 0
    px = sorted(gray.crop((x0, y0, x1, y1)).tobytes())
    return px[int(len(px) * .985)] - px[int(len(px) * .015)]


def overlap(a, b):
    w, h = min(a[2], b[2]) - max(a[0], b[0]), min(a[3], b[3]) - max(a[1], b[1])
    if w <= 0 or h <= 0:
        return 0
    return w * h / max(1, min((a[2] - a[0]) * (a[3] - a[1]), (b[2] - b[0]) * (b[3] - b[1])))


def seen_at(box, seen):
    """What OCR read where this word sits."""
    hit = [s for s in seen if overlap(box, s[1]) > .3]
    return " ".join(s[0] for s in sorted(hit, key=lambda s: s[1][0])), hit


def look_again(img, boxes):
    """Second look at the doubtful words: cut out, enlarged, one under another, read in one go."""
    from PIL import Image, ImageOps
    out = []
    for at in range(0, len(boxes), 60):
        cells = []
        for b in boxes[at:at + 60]:
            c = img.crop((max(0, int(b[0]) - 3), max(0, int(b[1]) - 3), min(img.width, int(b[2]) + 4), min(img.height, int(b[3]) + 4))).convert("L")
            px = sorted(c.tobytes())
            if px[len(px) // 2] < 110:           # light words on a dark ground
                c = ImageOps.invert(c)
            k = min(4.0, 44 / max(1, c.height), 1600 / max(1, c.width))
            cells.append(ImageOps.expand(ImageOps.autocontrast(c.resize((max(1, int(c.width * k)), max(1, int(c.height * k))), Image.LANCZOS)), 14, 255))
        sheet = Image.new("L", (max(c.width for c in cells) + 40, sum(c.height + 10 for c in cells)), 255)
        spans, y = [], 0
        for c in cells:
            sheet.paste(c, (20, y)); spans.append((y, y + c.height)); y += c.height + 10
        got = ocr(sheet, 6)
        for y0, y1 in spans:
            mine = [g for g in got if y0 <= (g[1][1] + g[1][3]) / 2 < y1]
            out.append((" ".join(g[0] for g in mine), min((g[2] for g in mine), default=0)))
    return out


def matches(text, shown):
    return bool(shown) and (same(text, shown) or (len(norm(text)) > 1 and norm(text) in norm(shown)))


def check_page(img, words):
    """Sort the text layer into seen, unsure and withheld; add words that exist only as a picture."""
    gray = img.convert("L")
    seen = ocr(img, 3)
    keep, withheld, unsure, doubt, used = [], [], [], [], set()
    for text, box in words:
        if box[2] <= 0 or box[3] <= 0 or box[0] >= img.width or box[1] >= img.height:
            withheld.append((text, box, "off the page")); continue
        if not norm(text):                       # bullets and dashes: keep if there is ink
            if contrast(gray, box) >= MIN_CONTRAST:
                keep.append((text, box))
            continue
        if box[3] - box[1] < MIN_HEIGHT and box[2] - box[0] < MIN_HEIGHT * max(2, len(text)):
            withheld.append((text, box, "too small to read")); continue
        got, hit = seen_at(box, seen)
        if matches(text, got):
            keep.append((text, box)); used.update(id(h) for h in hit)
        elif contrast(gray, box) < MIN_CONTRAST:
            withheld.append((text, box, "no visible ink"))
        else:
            doubt.append((text, box, got, hit))
    for (text, box, got, hit), (again, conf) in zip(doubt, look_again(img, [d[1] for d in doubt]) if doubt else []):
        if matches(text, again):
            keep.append((text, box)); used.update(id(h) for h in hit); continue
        conf = max(conf, min((h[2] for h in hit), default=0))
        shown = got if hit and norm(got) else again
        number = norm(text).isdigit() and norm(shown).isdigit()
        if conf >= SURE and (number or max(len(norm(text)), len(norm(shown))) >= 3):
            withheld.append((text, box, "the page shows something else"))
            if not hit:                          # otherwise the words OCR saw go in below
                keep.append((shown, box))
        else:
            unsure.append((text, box)); keep.append((text + "[?]", box)); used.update(id(h) for h in hit)
    boxes = [b for _, b in keep]
    for s in seen:                               # scans, stamps, logos
        if id(s) not in used and s[2] >= 50 and norm(s[0]) and not any(overlap(s[1], b) > .3 for b in boxes):
            keep.append((s[0], s[1]))
    return keep, withheld, unsure


def lay_out(words):
    """Words back into lines, top to bottom."""
    lines = []
    for t, b in sorted(words, key=lambda w: (w[1][1] + w[1][3]) / 2):
        mid, h = (b[1] + b[3]) / 2, max(8, b[3] - b[1])
        for ln in reversed(lines[-6:]):
            if abs(ln["mid"] - mid) < .5 * max(8, min(h, ln["h"])):
                ln["w"].append((t, b)); break
        else:
            lines.append({"mid": mid, "h": h, "w": [(t, b)]})
    out = []
    for ln in lines:
        s, end = "", None
        for t, b in sorted(ln["w"], key=lambda w: w[1][0]):
            s += ("" if end is None else "    " if b[0] - end > 3 * max(10, ln["h"]) else " ") + t
            end = b[2]
        out.append(s)
    return "\n".join(out)


def read(path):
    from PIL import Image
    Image.MAX_IMAGE_PIXELS = 60_000_000
    head = open(path, "rb").read(1024)
    pages = []
    if b"%PDF-" in head:
        import pypdfium2 as pdfium
        pdf = pdfium.PdfDocument(path)
        try:
            pdf.init_forms()
        except Exception:
            pass
        total = len(pdf)
        for n in range(min(total, MAX_PAGES)):
            page = pdf[n]
            w, h = page.get_size()
            scale = min(DPI / 72, 4500 / max(w, h, 1))
            img = page.render(scale=scale, may_draw_forms=True).to_pil().convert("RGB")
            pages.append((n + 1, *check_page(img, layer_words(page, scale, img.height))))
    else:
        img = Image.open(path); img.load()
        total = 1
        pages.append((1, *check_page(img.convert("RGB"), [])))
    return {"pages": [{"page": n, "text": lay_out(k), "withheld": [{"text": t, "why": y, "at": [round(v) for v in b]} for t, b, y in w],
                       "unsure": len(u)} for n, k, w, u in pages],
            "pages_total": total}


def main():
    a = argparse.ArgumentParser(prog="read-as-seen", description="Print the words a person would see in a PDF or picture.")
    a.add_argument("file")
    a.add_argument("--json", action="store_true", help="machine-readable, still without the withheld words")
    a.add_argument("--save-withheld", metavar="FILE", help="write the withheld words to FILE, for a person to look at")
    a.add_argument("--raw", action="store_true", help=argparse.SUPPRESS)
    o = a.parse_args()
    if sys.platform == "linux":
        resource.setrlimit(resource.RLIMIT_AS, (3 << 30, 3 << 30))
        resource.setrlimit(resource.RLIMIT_CPU, (240, 240))
    try:
        r = read(o.file)
    except Exception as e:
        print(f"read-as-seen: nothing was read, this file could not be opened safely ({type(e).__name__})", file=sys.stderr)
        return 1
    if o.raw:
        json.dump(r, sys.stdout)
        return 0
    bad = [(p["page"], w) for p in r["pages"] for w in p["withheld"]]
    if o.save_withheld:
        with open(o.save_withheld, "w") as f:
            json.dump([{"page": n, **w} for n, w in bad], f, ensure_ascii=False, indent=1)
    why = {}
    for n, w in bad:
        why.setdefault((n, w["why"]), []).append(w)
    notes = [f"page {n}: {len(v)} word{'s' * (len(v) > 1)} withheld, {y}" for (n, y), v in why.items()]
    for p in r["pages"]:
        if p["unsure"]:
            notes.append(f"page {p['page']}: {p['unsure']} word{'s' * (p['unsure'] > 1)} marked [?]: there is ink, but it could not be read back")
    if r["pages_total"] > len(r["pages"]):
        notes.append(f"only the first {len(r['pages'])} of {r['pages_total']} pages were read")
    if o.json:
        print(json.dumps({"pages": [{"page": p["page"], "text": p["text"]} for p in r["pages"]], "notes": notes}, ensure_ascii=False))
    else:
        for p in r["pages"]:
            print(f"--- page {p['page']} ---\n{p['text']}\n")
        print("--- read-as-seen ---\n" + ("\n".join(notes) if notes else "text layer and page agree"))
    return 3 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
