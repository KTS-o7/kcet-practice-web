"""Read a 2IIM CAT paper page: the questions, their options, and the answer by option text.

2IIM shuffles the options and names the correct one by its text, so the answer here is
independent of the option order. The order comes from the printed booklet instead.
"""
from __future__ import annotations

import re
from html.parser import HTMLParser

VOID = {"br", "img", "hr", "meta", "link", "input", "source", "area", "base", "col",
        "embed", "param", "track", "wbr"}


class Node:
    def __init__(self, tag, attrs=None):
        self.tag = tag
        self.attrs = dict(attrs or [])
        self.items = []          # ordered: ("t", str) | ("n", Node)

    @property
    def kids(self):
        return [i[1] for i in self.items if i[0] == "n"]

    def cls(self):
        return self.attrs.get("class", "")

    def text(self):
        out = []

        def walk(n):
            for kind, val in n.items:
                if kind == "t":
                    out.append(val)
                elif val.tag == "br":
                    out.append("\n")
                elif val.tag == "img":
                    out.append("[IMG %s]" % val.attrs.get("src", ""))
                else:
                    walk(val)
        walk(self)
        s = "".join(out).replace("\xa0", " ")
        s = re.sub(r"[ \t]+", " ", s)
        s = re.sub(r" *\n *", "\n", s)
        s = re.sub(r"\n{2,}", "\n\n", s)
        return s.strip()


class Tree(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.root = Node("#root")
        self.stack = [self.root]

    def handle_starttag(self, tag, attrs):
        n = Node(tag, attrs)
        self.stack[-1].items.append(("n", n))
        if tag not in VOID:
            self.stack.append(n)

    def handle_startendtag(self, tag, attrs):
        self.stack[-1].items.append(("n", Node(tag, attrs)))

    def handle_endtag(self, tag):
        for i in range(len(self.stack) - 1, 0, -1):
            if self.stack[i].tag == tag:
                del self.stack[i:]
                break

    def handle_data(self, data):
        self.stack[-1].items.append(("t", data))


def find_all(node, pred):
    out = []
    for k in node.kids:
        if pred(k):
            out.append(k)
        out += find_all(k, pred)
    return out


def norm(s):
    s = (s or "").replace("’", "'").replace("‘", "'").replace("“", '"').replace("”", '"')
    s = s.replace("—", "-").replace("–", "-").replace("−", "-")
    return re.sub(r"\s+", " ", s).strip()


def clean_math(s):
    s = re.sub(r"\\\[(.*?)\\\]", lambda m: "$$" + m.group(1) + "$$", s, flags=re.S)
    s = re.sub(r"\\\((.*?)\\\)", lambda m: "$" + m.group(1) + "$", s, flags=re.S)
    s = s.replace("\\mathrm{~", "\\mathrm{ ").replace("\\,", " ").replace("\\;", " ")
    return s


def paragraphs(raw):
    """The passage or set text of a group, as markdown paragraphs."""
    raw = raw.strip()
    for intro in ("The passage below is accompanied by four questions. Based on the passage, choose the best answer for each question.",
                  "The passage below is accompanied by a set of questions. Choose the best answer for each question."):
        if raw.startswith(intro):
            raw = raw[len(intro):].strip()
    out = []
    for part in re.split(r"\n\s*\n|\n", raw):
        part = part.strip()
        if not part:
            continue
        part = clean_math(norm(part))
        if re.match(r"^\d\.\s", part):          # a numbered information list
            items = re.split(r"(?<![\d.])(\d)\.\s+", part)
            buf = []
            for i in range(1, len(items) - 1, 2):
                buf.append(items[i] + ". " + items[i + 1])
            part = "\n".join(buf)
        out.append(part)
    return "\n\n".join(out)


def parse_paper_page(path):
    """The questions of one section of one 2IIM paper page.

    Returns a list of {stem, options, key_text, images, group}: the stem carries the group's
    passage when the question needs one, the answer is the text of the correct option.
    """
    tree = Tree()
    tree.feed(open(path, encoding="utf-8", errors="replace").read())
    ols = find_all(tree.root, lambda n: n.tag == "ol" and "ques" in n.cls())
    if not ols:
        return []
    questions = []
    passage = ""
    group_images = []
    children = []
    for ol in ols:                      # some pages split the paper into several blocks
        children += ol.kids
    for child in children:
        if child.tag == "p":
            passage = paragraphs(child.text())
            group_images = [x.attrs.get("src", "") for x in find_all(child, lambda n: n.tag == "img")]
            continue
        if child.tag != "li":
            continue
        stem = ""
        for k in child.kids:
            if k.tag == "h4":
                continue
            if k.tag == "p":
                stem = k.text().strip()
                break
            if k.tag == "div":
                break
        options = []
        marked = None
        for co in find_all(child, lambda n: n.tag == "ol" and "choice" in n.cls()):
            for o in co.kids:
                if o.tag == "li":
                    t = o.text().strip()
                    if t:
                        options.append(clean_math(norm(t)))
                        # some years mark the right option with a class instead of a tooltip
                        if "cans" in o.cls().lower().replace(" ", ""):
                            marked = len(options) - 1
        key_text = None
        for d in find_all(child, lambda n: n.tag == "div" and "tooltip" in n.cls()):
            if re.sub(r"\s+", " ", d.text()).startswith("Correct Answer"):
                sp = find_all(d, lambda n: n.tag == "span" and "tooltiptext" in n.cls())
                if sp:
                    raw = sp[0].text().strip()
                    m = re.match(r"Choice\s*([1-4A-D])\b", raw) or re.search(r"\bChoice\s*([1-4A-D])\b\s*$", raw)
                    if m:
                        c = m.group(1)
                        n = int(c) - 1 if c.isdigit() else ord(c.upper()) - 65
                        if 0 <= n < len(options):
                            key_text = options[n]
                        else:
                            key_text = raw
                    else:
                        key_text = raw
        if key_text is None and marked is not None:
            key_text = options[marked]
        images = [x.attrs.get("src", "") for x in find_all(child, lambda n: n.tag == "img")]
        body = clean_math(norm(stem))
        if passage and len(body) < 300:
            body = passage + ("\n\n" + body if body else "")
        questions.append({
            "stem": body,
            "question": clean_math(norm(stem)),
            "options": options,
            "key_text": key_text,
            "images": [i for i in list(images) + list(group_images) if i and "logo" not in i],
            "group": passage,
        })
    return questions
