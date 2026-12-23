# Builds the website's home page (docs/index.html) from tools/site/template.html,
# README.md (the feature index and the tool table) and the page's own FAQ (for the
# FAQPage data).
# Usage: python tools/site/build.py        (from anywhere; standard library only)
import html, json, pathlib, re

HERE = pathlib.Path(__file__).resolve().parent
REPO = HERE.parent.parent
GH = 'https://github.com/zaimzamzuri/own-devkit/blob/main/'

# Rows of the README's "Why developers use it" table, by the part of the index they go in.
GROUPS = [
    ('Projects', 'Drop a folder in and it runs: read from its own files, set up, and served at NAME.localhost.',
     ['Projects first', 'New or existing', 'Projects at `NAME.localhost`', 'HTTPS, locally', '.htaccess, when you need it']),
    ('Versions and tools', 'Exactly the versions you want, from their makers, side by side, switched without touching PATH.',
     ['Only what you pick', 'Official builds, checked', 'Versions side by side', 'Per-project versions', 'PATH, only if you want', 'Your own builds', 'Up to date by itself']),
    ('Portable, free and yours', 'One folder that is the whole kit: on your PC or Mac, or on a USB stick that works on any other.',
     ['Free, and yours', 'Portable or installed', 'Your editor, in the kit', 'In the tray, from sign-in', 'Light and dark']),
    ('Services, databases and debugging', 'Databases, mail, a cache and a debugger that run quietly on this computer only, and say why when a port is taken.',
     ['Services that stay quiet', 'Your databases, in the browser', 'A Redis-compatible cache', 'Mail that never leaves', 'Step debugging']),
    ('Pulse, Ctrl+K and sharing', 'See what your projects are doing, do anything by typing, and show your work to a phone or the world.',
     ['Pulse', 'Ctrl+K', 'Share it', 'A window and a command line']),
]
SELL = {
    'Stacks': 'A whole stack in one go, and the same one on a teammate\'s computer.',
    'Every tool': 'On Windows, each one from its makers\' own downloads, pinned to a SHA-256 before it\'s unpacked.',
    'On a Mac': 'The same OWN DevKit as a Mac app, and what\'s different there.',
    'Set up for you': 'Each tool arrives configured the way a developer would set it up, with nothing to edit.',
    'The command line': 'Everything the window does, typed: `own` for scripts and terminals.',
    'Backups': 'Every project and its database, on your schedule, restorable file by file.',
    'From your PC to your server': 'One click from a project to its site on your own server, and the database both ways.',
    'New tool versions between releases': 'New tool versions the day they\'re out, from a list only the project can sign.',
    'Privacy and safety': 'Nothing runs as administrator, nothing is sent home, and every download is checked.',
}


DEMO_TOOLS = ('php', 'composer', 'node', 'bun', 'python', 'go', 'ruby', 'mariadb', 'postgresql', 'garnet', 'mailpit', 'caddy')


def slug(s):
    s = re.sub(r'<[^>]+>', '', s)
    s = re.sub(r'[`*()]', '', s.lower())
    return re.sub(r'[^a-z0-9]+', '-', s).strip('-')


def link_url(url):
    if url.startswith('http'):
        return url
    if url.startswith('#'):
        return 'https://github.com/zaimzamzuri/own-devkit#' + url[1:]
    return GH + url


def inline(t):
    t = html.escape(t, quote=False)
    codes = []

    def keep(m):
        codes.append(m.group(1))
        return f'\u0000{len(codes) - 1}\u0000'
    t = re.sub(r'`([^`]+)`', keep, t)
    t = re.sub(r'\[([^\]]+)\]\(([^)]+)\)', lambda m: f'<a href="{link_url(m.group(2))}">{m.group(1)}</a>', t)
    t = re.sub(r'\*\*(.+?)\*\*', r'<b>\1</b>', t)
    t = re.sub(r'(?<![\w*])\*(?!\s)(.+?)(?<!\s)\*(?![\w*])', r'<i>\1</i>', t)
    t = re.sub('\u0000(\\d+)\u0000', lambda m: '<code>' + codes[int(m.group(1))] + '</code>', t)
    return t


def section(src, title):
    """The text of a README '## title' section, up to the next '## '."""
    return re.split(r'\n## ', src.split(f'\n## {title}\n', 1)[1], maxsplit=1)[0]


def details(src, title):
    m = re.search(r'<summary><b>' + re.escape(title) + r'</b></summary>(.*?)</details>', src, re.S)
    return m.group(1)


def table(text):
    rows = []
    for ln in text.split('\n'):
        ln = ln.strip()
        if not ln.startswith('|'):
            continue
        cells = [c.strip() for c in ln.strip('|').split('|')]
        if all(re.fullmatch(r':?-+:?', c) for c in cells if c) and any(cells):
            continue
        rows.append(cells)
    return rows


def bullets(text):
    return [m.group(1).strip() for m in re.finditer(r'^- (.+)$', text, re.M)]


class Index:
    def __init__(self):
        self.ids, self.parts = set(), []

    def item(self, title, body):
        base = slug(title) or 'feature'
        fid, k = base, 2
        while fid in self.ids:
            fid, k = f'{base}-{k}', k + 1
        self.ids.add(fid)
        b = f'<b>{inline(title)}</b>' if title else ''
        sep = ' ' if title and body else ''
        return f'<li id="f-{fid}">{b}{sep}{inline(body)}</li>'

    def part(self, name, sell, items):
        self.parts.append((name, sell, items))

    def html(self):
        out, total = [], 0
        for n, (name, sell, items) in enumerate(self.parts, 1):
            total += len(items)
            out.append(
                f'<details class="dk-dir" id="d-{slug(name)}">'
                f'<summary><span class="dk-ico" aria-hidden="true"></span>'
                f'<span class="dk-dn"><b>{html.escape(name)}</b><span>{inline(sell)}</span></span>'
                f'<span class="dk-dc">{len(items)} <small>items</small></span></summary>'
                f'<ul class="dk-files">{"".join(items)}</ul></details>')
        return '\n'.join(out), total, len(self.parts)


def lead_title(text):
    """'**Title.** rest' or '**Title**: rest' -> (Title, rest)."""
    m = re.match(r'\*\*(.+?)\*\*[.:]?\s*(.*)', text, re.S)
    if m:
        return m.group(1).rstrip('.:'), m.group(2)
    return '', text


def build_index(src):
    ix = Index()
    why = {r[0].strip('*'): r[1] for r in table(section(src, 'Why developers use it')) if r[0].startswith('**')}
    used = set()
    for name, sell, titles in GROUPS:
        items = []
        for t in titles:
            items.append(ix.item(t, why[t]))
            used.add(t)
        ix.part(name, sell, items)

    st = details(src, 'Stacks: ready-made, and your own')
    paras = [p.strip() for p in re.split(r'\n\s*\n', re.sub(r'```.*?```', '', st, flags=re.S)) if p.strip() and p.strip() != '<br>']
    items = [ix.item('Stacks for the team', why['Stacks for the team'])]
    used.add('Stacks for the team')
    for p in paras:
        t, rest = lead_title(p)
        if rest.endswith(':'):  # the example that followed isn't in the index
            rest = rest.replace('writes this, ', 'writes the versions in use to `own-stack.json`, ').rstrip(':') + '.'
        items.append(ix.item(t, rest))
    ix.part('Stacks', SELL['Stacks'], items)

    rows = table(section(src, "What's in it").split('<details>')[0])[1:]
    items = []
    for tool, vers, frm in rows:
        name = tool.strip('*')
        items.append(ix.item(name, f'{vers}, from {frm}'))
    ix.part('Every tool', SELL['Every tool'], items)

    ix.part('On a Mac', SELL['On a Mac'], [ix.item(re.sub(r'\*\*', '', t), s) for t, s in mac_table(src)])

    rows = table(details(src, 'How each is set up for you'))[1:]
    ix.part('Set up for you', SELL['Set up for you'], [ix.item(t, s) for t, s in rows])

    cli = re.search(r'```text\n(own list.*?)```', details(src, 'The command line'), re.S).group(1)
    items = []
    for ln in cli.strip().split('\n'):
        m = re.match(r'(own .+?)\s{2,}(.+)', ln)
        if m:
            items.append(ix.item('', f'`{m.group(1).strip()}`: {m.group(2).strip()}'))
    ix.part('The command line', SELL['The command line'], items)

    bk = section(src, 'Backups')
    items = [ix.item('Backups, on your schedule', why['Backups, on your schedule'])]
    used.add('Backups, on your schedule')
    for b in bullets(bk):
        t, rest = lead_title(b)
        items.append(ix.item(t or 'Made by restic', rest))
    ix.part('Backups', SELL['Backups'], items)

    pub = section(src, 'From your PC to your server')
    items = [ix.item('Publish', why['Publish'])]
    used.add('Publish')
    for b in bullets(pub):
        t, rest = lead_title(b)
        items.append(ix.item(t, rest))
    ix.part('From your PC to your server', SELL['From your PC to your server'], items)

    nv = section(src, 'New tool versions between releases')
    first = re.split(r'\n\s*\n', nv.strip())[0]
    items = [ix.item('A signed list every day', first),
             ix.item('Taken only if', '; '.join(re.sub(r'[;.]$', '', b) for b in bullets(nv)) + '.')]
    items.append(ix.item('Checked again', 'Every download is still checked against its SHA-256 before it\'s unpacked.'))
    ix.part('New tool versions between releases', SELL['New tool versions between releases'], items)

    items = [ix.item('', b) for b in bullets(details(src, 'Privacy and safety'))]
    for b in bullets(section(src, 'Code signing').split('###')[0]):
        items.append(ix.item('', b))
    ix.part('Privacy and safety', SELL['Privacy and safety'], items)

    missing = set(why) - used - {t for _, _, ts in GROUPS for t in ts}
    assert not missing, missing
    return ix.html()


def tools_table(src):
    rows = table(section(src, "What's in it").split('<details>')[0])[1:]
    out, count = [], 0
    for tool, vers, frm in rows:
        name = tool.strip('*')
        count += len(name.split(' · '))
        vs = ''.join(f'<span>{html.escape(v.strip())}</span>' for v in re.split(r' · ', re.sub(r'\s*\(.*?\)', '', vers)))
        note = re.search(r'\((.*?)\)', vers)
        note = f'<small>{inline(note.group(1))}</small>' if note else ''
        out.append(f'<tr><th scope="row">{inline(tool)}</th><td><span class="dk-vers">{vs}</span>{note}</td><td>{inline(frm)}</td></tr>')
    return '\n'.join(out), count


def mac_table(src):
    """README's "On a Mac": [(what, how it is there)]."""
    return [(r[0], re.sub(r'\]\((\.github/[^)]+)\)', r'](https://github.com/zaimzamzuri/own-devkit/blob/main/\1)', r[1])) for r in table(section(src, 'On a Mac'))[1:]]


def mac_count():
    """The tools the Mac's list has to pick from: no helpers, and Xdebug, which comes inside its PHP."""
    tools = json.loads((REPO / 'internal/catalog/catalog-mac.json').read_text(encoding='utf-8'))['tools']
    return len([t for t in tools if t['name'] not in ('dotnet', 'cloudflared')]) + 1


def versions():
    """Each system's own versions, for the page's demos: {win: {php: [...], ...}, mac: {...}}."""
    out = {}
    for os, f, mb in (('win', 'catalog.json', {'8.4': 33.7, '8.3': 32.6}), ('mac', 'catalog-mac.json', {'8.4': 30.0, '8.3': 30.0})):
        tools = {t['name']: t['versions'] for t in json.loads((REPO / 'internal/catalog' / f).read_text(encoding='utf-8'))['tools']}
        out[os] = {n: [v['version'] for v in tools[n]] for n in DEMO_TOOLS if n in tools}
        for v in tools['php']:  # a PHP download's size in MB, when the list has it
            if v['line'] in mb and v.get('size', 0) > 1 << 20:
                mb[v['line']] = round(v['size'] / (1 << 20), 1)
        out[os]['mb'] = mb
    return out


def faq_jsonld(page):
    sec = re.search(r'<section[^>]*id="faq".*?</section>', page, re.S).group(0)
    qs = []
    for q, a in re.findall(r'<details><summary>(.*?)</summary>(.*?)</details>', sec, re.S):
        def text(s):
            return html.unescape(re.sub(r'\s+', ' ', re.sub(r'<[^>]+>', '', s))).strip()
        qs.append({'@type': 'Question', 'name': text(q), 'acceptedAnswer': {'@type': 'Answer', 'text': text(a)}})
    return json.dumps({'@context': 'https://schema.org', '@type': 'FAQPage', 'mainEntity': qs}, indent=2, ensure_ascii=False)


def version(src_changelog):
    return re.search(r'^## v(\d+\.\d+\.\d+)', src_changelog, re.M).group(1)


def main():
    src = (REPO / 'README.md').read_text(encoding='utf-8').replace('\r\n', '\n')
    ver = version((REPO / 'CHANGELOG.md').read_text(encoding='utf-8'))
    feats, total, nparts = build_index(src)
    trows, tcount = tools_table(src)
    page = (HERE / 'template.html').read_text(encoding='utf-8')
    page = (page.replace('{{FEATURE_COUNT}}', str(total)).replace('{{PART_COUNT}}', str(nparts))
                .replace('{{TOOL_COUNT}}', str(tcount)).replace('{{TOOLS_ROWS}}', trows)
                .replace('{{MAC_ROWS}}', '\n'.join(f'<tr><th scope="row">{inline(t)}</th><td>{inline(s)}</td></tr>' for t, s in mac_table(src)))
                .replace('{{MAC_COUNT}}', str(mac_count()))
                .replace('{{VERSION}}', ver).replace('{{FEATURES}}', feats))
    vs = versions()
    page = page.replace('{{VERSIONS}}', json.dumps(vs, separators=(',', ':')))
    page = re.sub(r'\{\{V:(\w+):([\d.]+)\}\}', lambda m: next(v for v in vs['win'][m.group(1)] if v.startswith(m.group(2) + '.')), page)
    page = page.replace('{{FAQ_JSONLD}}', faq_jsonld(page))
    left = re.findall(r'\{\{[A-Z_]+\}\}', page)
    assert not left, left
    (REPO / 'docs/index.html').write_bytes(page.encode('utf-8'))
    print(f'docs/index.html: {len(page.encode("utf-8")) // 1024} KB, v{ver}, {nparts} parts, {total} features, {tcount} tools')


if __name__ == '__main__':
    main()
