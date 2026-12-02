"""Check URL metadata in the exact AIOS Pages artifact that will be uploaded."""

from html.parser import HTMLParser
from pathlib import Path
import sys
from urllib.parse import quote
from xml.etree import ElementTree

ORIGIN = "https://cli.rexai.top"


class CanonicalLinks(HTMLParser):
    def __init__(self, path):
        super().__init__()
        self.urls = []
        self.feed(path.read_text(encoding="utf-8").split("</head>", 1)[0])

    def handle_starttag(self, tag, attrs):
        values = dict(attrs)
        if tag == "link" and values.get("rel") == "canonical":
            self.urls.append(values.get("href"))


def sitemap_urls(path):
    locs = [loc.text for loc in ElementTree.parse(path).findall("{*}url/{*}loc")]
    if not locs or len(set(locs)) != len(locs):
        raise ValueError(f"Empty or duplicate sitemap entries in {path}")
    return set(locs)


def check(site):
    roots = [site, *(site / lang for lang in ("zh", "ja", "ko"))]
    pages = {ORIGIN + "/": site / "index.html"}
    blogs = set()
    for root in roots:
        for section in ("docs", "blog"):
            section_root = root / section
            if not (section_root / "index.html").is_file():
                raise ValueError(f"Missing localized landing page {section_root}")
            for path in section_root.rglob("index.html"):
                url = f"{ORIGIN}/{quote(path.parent.relative_to(site).as_posix(), safe='/')}/"
                pages[url] = path
                if section == "blog":
                    blogs.add(url)
    for url, path in pages.items():
        if CanonicalLinks(path).urls != [url]:
            raise ValueError(f"Incorrect canonical on {path}: expected {url}")
    legacy = site / "getting-started" / "index.html"
    if CanonicalLinks(legacy).urls != [ORIGIN + "/docs/getting-started/"]:
        raise ValueError(f"Incorrect canonical on legacy page {legacy}")
    for filename, expected in (("sitemap.xml", set(pages)), ("blog/sitemap.xml", blogs)):
        if sitemap_urls(site / filename) != expected:
            raise ValueError(f"{filename} does not match the built canonical pages")
    robots = (site / "robots.txt").read_text(encoding="utf-8").splitlines()
    for filename in ("sitemap.xml", "blog/sitemap.xml"):
        if f"Sitemap: {ORIGIN}/{filename}" not in robots:
            raise ValueError(f"robots.txt does not advertise {filename}")
    print(f"Verified {len(pages)} AIOS canonical pages and {len(blogs)} blog sitemap entries")


if __name__ == "__main__":
    check(Path(sys.argv[1]))
