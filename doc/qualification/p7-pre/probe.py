#!/usr/bin/env python3
"""P7 requalification for the unwrapped pre profile, 2026-12-09.

Run with --help. All rendering uses disposable site/theme/project copies.
A zero exit establishes automated checks; inspect every raster before acceptance.
"""
import argparse
import difflib
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile


def sha(data):
    return hashlib.sha256(data).hexdigest()


def inventory(root):
    return {str(p.relative_to(root)): sha(p.read_bytes())
            for p in sorted(root.rglob('*')) if p.is_file() and '.git' not in p.parts}


def write_json(path, value):
    path.write_text(json.dumps(value, indent=2, ensure_ascii=False) + '\n')


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('--site', type=Path, required=True)
    ap.add_argument('--oink', type=Path, required=True)
    ap.add_argument('--modules', type=Path, required=True)
    ap.add_argument('--go', required=True)
    ap.add_argument('--hugo', required=True)
    ap.add_argument('--work', type=Path)
    ap.add_argument('--mono-font', type=Path, required=True, help='Local Inconsolata static TrueType face')
    ap.add_argument('--allow-temporary-tyse-modfile', action='store_true',
                    help='Allow a recorded dependency-graph update in a disposable modfile only')
    a = ap.parse_args()
    root = (a.work or Path(tempfile.mkdtemp(prefix='tyse-p7-pre-'))).resolve()
    root.mkdir(exist_ok=True)
    for folder in ['bin', 'logs', 'tmp', 'fixtures', 'pdfs', 'probe', 'gocache']:
        (root / folder).mkdir(exist_ok=True)
    sources = {'site': a.site.resolve(), 'oink': a.oink.resolve(),
               'integration': a.modules / 'hugo-adapter/integration/oink'}
    original_path = root / 'originals-before.json'
    if original_path.exists():
        originals = json.loads(original_path.read_text())
        assert all(Path(originals[k]['source']).resolve() == v.resolve()
                   for k, v in sources.items())
    else:
        originals = {k: {'source': str(v), 'files': inventory(v)} for k, v in sources.items()}
        write_json(original_path, originals)
    for name, source in sources.items():
        if not (root / name).exists():
            shutil.copytree(source, root / name, ignore=shutil.ignore_patterns('.git'))
    env = os.environ.copy()
    for name in list(env):
        if name.startswith('HUGO_') or name in ['GOOGLE_FONTS_API_KEY', 'FONTFIND_TEST_FONTTOOLS_PYTHON']:
            env.pop(name)
    env.update(GOTOOLCHAIN='local', GOWORK='off', GOPROXY='off', GOSUMDB='off',
               HUGO_MODULE_WORKSPACE='off', HUGO_MODULE_PROXY='off', CGO_ENABLED='0',
               GOCACHE=str(root / 'gocache'), TMPDIR=str(root / 'tmp'))
    commands = []
    observations = {}
    report = {'work': str(root), 'commands': commands, 'observations': observations}
    modules = ['hugo-adapter', 'tyse', 'fontfind', 'w3c-dom', 'pagelayout',
               'css-box-layout', 'typography', 'khipu', 'opentype', 'docrender', 'tytui', 'uax']
    source_bytes = {name: {str(p.relative_to(a.modules / name)): sha(p.read_bytes())
                          for p in sorted((a.modules / name).rglob('*'))
                          if p.is_file() and '.git' not in p.parts
                          and (p.suffix == '.go' or p.name in ['go.mod', 'go.sum'])}
                    for name in modules}
    report['source_identities'] = {name: {'files': len(files),
        'sha256': sha(json.dumps(files, sort_keys=True).encode())} for name, files in source_bytes.items()}

    def run(label, args, expected=0, cwd=None):
        args = [str(x) for x in args]
        cp = subprocess.run(args, cwd=cwd or root, env=env, capture_output=True, timeout=300)
        out = cp.stdout.decode('utf-8', errors='replace')
        err = cp.stderr.decode('utf-8', errors='replace')
        (root / f'logs/{label}.stdout').write_text(out)
        (root / f'logs/{label}.stderr').write_text(err)
        commands.append({'label': label, 'args': args, 'cwd': str(cwd or root),
                         'exit': cp.returncode, 'stderr': err})
        write_json(root / 'report.json', report)
        print(f'{label}: exit {cp.returncode}', flush=True)
        if expected is not None:
            assert cp.returncode == expected, f'{label}: {err}'
        return cp.returncode, out, err

    for module, cmd in [('hugo-adapter', 'tyse-hugo'), ('tyse', 'tyse'), ('fontfind', 'fontfind')]:
        args = [a.go, 'build', '-mod=readonly', '-buildvcs=false',
                '-o', root / 'bin' / module, './cmd/' + cmd]
        code, _, err = run(f'build-{module}', args, expected=None, cwd=a.modules / module)
        if code:
            assert module == 'tyse' and a.allow_temporary_tyse_modfile and 'updates to go.mod needed' in err, err
            original = (a.modules / module / 'go.mod').read_text()
            temporary = re.sub(r'=> ../([a-z0-9-]+)', lambda m: '=> ' + str(a.modules / m[1]), original)
            modfile = root / 'tyse-probe.mod'
            modfile.write_text(temporary)
            shutil.copyfile(a.modules / module / 'go.sum', root / 'tyse-probe.sum')
            args[2:3] = ['-mod=mod', '-modfile=' + str(modfile)]
            run('build-tyse-temporary-modfile', args, cwd=a.modules / module)
            normalized = modfile.read_text().replace(str(a.modules) + '/', '../')
            observations['tyse_modfile_delta'] = ''.join(difflib.unified_diff(
                original.splitlines(True), normalized.splitlines(True),
                fromfile='checkout go.mod', tofile='disposable modfile'))
    tools = {name: {'path': str(root / 'bin' / name), 'sha256': sha((root / 'bin' / name).read_bytes())}
             for name in ['hugo-adapter', 'tyse', 'fontfind']}
    tools['hugo'] = {'path': str(Path(a.hugo).resolve()), 'sha256': sha(Path(a.hugo).read_bytes())}
    report['tools'] = tools
    run('hugo-version', [a.hugo, 'version'])
    run('go-version', [a.go, 'version'])
    for name in ['tyse', 'fontfind', 'hugo-adapter']:
        run(name + '-build-info', [a.go, 'version', '-m', root / 'bin' / name])

    adapter = [root / 'bin/hugo-adapter', '--adapter-config', root / 'adapter.yaml', '--format=json']
    run('configure-site', adapter + ['configure', 'site', '--source', root / 'site',
        '--hugo-executable', a.hugo, '--hugo-config', 'hugo.yaml', '--environment', 'development',
        '--work-dir', root / 'work', '--integration-dir', root / 'integration', '--prepare-assembly',
        '--git-info=false', '--clock', '2026-12-09T12:00:00Z', '--base-url', 'https://example.test/manual/',
        '--set-env', f'HUGO_MODULE_REPLACEMENTS=github.com/pgsty/oink -> {root / "oink"}'])
    run('configure-publication', adapter + ['configure', 'publication', 'starter-book', '--root', '/book',
                                           '--language', 'en', '--page-template', 'book-a5'])
    run('configure-proof', adapter + ['configure', 'proof', 'chapter-2', '--publication', 'starter-book',
                                     '--include', '/book/02-structure', '--root-content', 'omit', '--toc=true'])
    run('configure-use', adapter + ['configure', 'use', 'chapter-2'])
    _, out, _ = run('hugo-plan', adapter + ['hugo', 'plan'])
    planned = json.loads(out)
    plan_id = planned['data']['plan']['plan_id']
    run('hugo-apply', adapter + ['hugo', 'apply', plan_id])
    _, out, _ = run('assemble', adapter + ['assemble'])
    assembly = json.loads(out)['data']
    source_html = Path(assembly['artifacts']['html'])
    manifest = Path(assembly['artifacts']['manifest'])
    raw = source_html.read_text()
    report['assembly'] = assembly

    inputs = root / 'font-inputs'
    inputs.mkdir(exist_ok=True)
    shutil.copyfile(a.modules / 'opentype/testdata/fonts/GentiumPlus-R.ttf', inputs / 'body.ttf')
    shutil.copyfile(a.mono_font, inputs / 'code.ttf')
    report['mono_source'] = {'path': str(a.mono_font), 'sha256': sha(a.mono_font.read_bytes())}
    catalog = root / 'catalog.txt'
    catalog.write_text(f'fontfind-fontconfig-v1\n{inputs / "body.ttf"}\tGentium Plus\t80\t0\t0\tFalse\n'
                       f'{inputs / "code.ttf"}\tInconsolata\t80\t0\t0\tFalse\n')
    requirements = root / 'requirements.yaml'
    requirements.write_text('default:\n  find:\n    name: ["Gentium Plus"]\n    weight: [400]\n    slant: [upright]\n'
                            'rules:\n  - family: monospace\n    find:\n      name: ["Inconsolata"]\n      weight: [400]\n      slant: [upright]\n')
    fonts = root / 'collected'
    ff = [root / 'bin/fontfind', 'collect', '--requirements', requirements,
          '--catalog', 'fontconfig:' + str(catalog), '--output', fonts, '--json']
    _, out, _ = run('collect', ff)
    observations['collection'] = json.loads(out)
    _, out, _ = run('collect-again', ff)
    observations['collection_again'] = json.loads(out)
    requirements.write_text('default:\n  find:\n    name: ["Gentium"]\n    weight: [400]\n    slant: [upright]\n')
    _, out, _ = run('collect-moderate', ff[:-2] + [root / 'moderate', '--json'])
    observations['moderate'] = json.loads(out)
    assert observations['moderate']['entries'][0]['match']['confidence'] == 'MODERATE'
    requirements.write_text('default:\n  find:\n    name: ["Missing P7 Family"]\n    weight: [400]\n    slant: [upright]\n')
    # Fontfind can return an alternative with reduced confidence: record it.
    code, out, _ = run('collect-alternative', ff[:-2] + [root / 'alternative', '--json'], expected=None)
    observations['alternative'] = {'exit': code, 'report': json.loads(out) if out.strip() else None}
    requirements.write_text('default:\n  find:\n    name: ["Gentium Plus"]\n    weight: [400]\n    slant: [upright]\n'
                            'rules:\n  - family: monospace\n    find:\n      name: ["Inconsolata"]\n      weight: [400]\n      slant: [upright]\n')
    fontfiles = list((fonts / 'fonts').glob('*.ttf'))
    assert fontfiles and all(p.stem == 'fontfind-' + sha(p.read_bytes()) for p in fontfiles)
    observations['font_digest_verified'] = True

    pages = root / 'pages.html'
    shutil.copyfile(a.modules / 'tyse/examples/pages.html', pages)
    css = Path(__file__).with_name('publication.css').read_text()

    def project(name, html, css_text=css, member_manifest=None, font_source=fonts, collection_report=None):
        p = root / 'fixtures' / name
        shutil.copytree(font_source, p)
        (p / 'document.html').write_text(html)
        (p / 'publication.css').write_text(css_text)
        (p / 'manifest.json').write_bytes(member_manifest or manifest.read_bytes())
        (p / 'collection-report.json').write_text(json.dumps(collection_report or observations['collection']))
        descriptor = {'schema_version': 1, 'generation': 'p7-' + name, 'html': 'document.html',
                      'styles': ['publication.css'], 'manifest': 'manifest.json', 'fonts': 'fonts.yaml',
                      'files': [{'path': str(f.relative_to(p)), 'size': f.stat().st_size,
                                 'sha256': sha(f.read_bytes())} for f in sorted(p.rglob('*')) if f.is_file()]}
        write_json(p / 'tyse-project.json', descriptor)
        return p

    def render(label, p, expected=None, output=None):
        return run(label, [root / 'bin/tyse', '--publication', p, '--template', pages,
                           '--output', output or root / 'pdfs' / (label + '.pdf')], expected=expected)

    sample = project('synthetic', (a.modules / 'tyse/examples/content.html').read_text(),
                     member_manifest=b'{"purpose":"synthetic consumer control; not chapter 2"}')
    relocated = root / 'relocated-project'
    shutil.move(sample, relocated)
    # Delete only disposable inputs; the real font and original catalogs are untouched.
    shutil.rmtree(inputs)
    catalog.unlink()
    observations['removed_font_source_and_catalog'] = True
    render('synthetic-relocated', relocated, expected=0)
    baseline_pdf = root / 'pdfs/synthetic-relocated.pdf'
    protected = root / 'pdfs/preserve-on-failure.pdf'
    shutil.copyfile(baseline_pdf, protected)
    preserved_sha = sha(protected.read_bytes())

    no_link = re.sub(r'<link\b[^>]*rel="stylesheet"[^>]*>', '', raw)
    assert raw.count('<link') == 1 and '<link' not in no_link
    assert '<ul class="tyse-toc">' in no_link and '<li>' in no_link
    assert re.findall(r'\bid="([^\"]*)"', raw) == re.findall(r'\bid="([^\"]*)"', no_link)
    assert re.findall(r'\bhref="(#[^\"]*)"', raw) == re.findall(r'\bhref="(#[^\"]*)"', no_link)
    pre_text = re.search(r'<pre><code[^>]*>(.*?)</code></pre>', raw, re.S).group(1)
    assert pre_text in no_link
    observations['chapter_semantics'] = {'member_count': len(assembly['outcome']['result']['manifest']['members']),
        'pre_lines': len(pre_text.splitlines()), 'pre_text_sha256': sha(pre_text.encode()),
        'contains_tabs': '\t' in pre_text, 'ids_and_fragment_links_preserved': True,
        'toc_ul_li_preserved': True, 'only_html_change': 'remove the single linked stylesheet element'}
    assert observations['chapter_semantics']['member_count'] == 1
    assert observations['chapter_semantics']['pre_lines'] == 6
    assert observations['chapter_semantics']['pre_text_sha256'] == 'f4c2a24d9680857f021d10f031fed63b69e51a83625157f292b4fdf086a0bb03'
    (root / 'chapter-original.html').write_text(raw)
    (root / 'chapter-prepared.html').write_text(no_link)
    shutil.copyfile(manifest, root / 'chapter-manifest.json')
    assembly_files_before = inventory(Path(assembly['artifacts']['html']).parent.parent)
    original_css = (root / 'integration/static/tyse/print.css').read_text()
    assert 'pre { white-space: pre; }' in original_css and 'overflow-wrap' not in original_css
    variants = [
        ('chapter-raw', raw, css, 1),
        ('chapter-original-css', no_link, original_css, 1),
        ('chapter-qualified', no_link, css, 0),
        ('chapter-authored-pre-wrap', no_link, css + 'pre {white-space:pre-wrap;}', 1),
    ]
    for name, html, styles, expected in variants:
        p = project(name, html, styles)
        code, _, err = render(name, p, expected=expected)
        observations[name] = {'exit': code, 'diagnostic': err, 'qualifies_chapter': expected == 0}
    chapter = root / 'fixtures/chapter-qualified'
    relocated_chapter = root / 'relocated-chapter'
    shutil.move(chapter, relocated_chapter)
    render('chapter-relocated', relocated_chapter, expected=0)
    observations['chapter_relocation_same_pdf'] = (root / 'pdfs/chapter-qualified.pdf').read_bytes() == (root / 'pdfs/chapter-relocated.pdf').read_bytes()
    assert observations['chapter_relocation_same_pdf']
    shutil.copyfile(root / 'pdfs/chapter-relocated.pdf', protected)
    preserved_sha = sha(protected.read_bytes())
    render('chapter-failure-preserves-pdf', root / 'fixtures/chapter-authored-pre-wrap', expected=1, output=protected)
    assert sha(protected.read_bytes()) == preserved_sha
    observations['failed_chapter_preserves_pdf'] = True

    for kind in ['unknown-field', 'tampered-font', 'missing-font', 'escaped-path']:
        p = root / 'fixtures' / kind
        shutil.copytree(relocated, p)
        desc = json.loads((p / 'tyse-project.json').read_text())
        font = next((p / 'fonts').glob('*.ttf'))
        if kind == 'unknown-field':
            desc['digest_scheme'] = 'tyse/file/v1'
        elif kind == 'tampered-font':
            font.write_bytes(font.read_bytes() + b'tamper')
        elif kind == 'missing-font':
            font.unlink()
        else:
            desc['html'] = '../document.html'
        write_json(p / 'tyse-project.json', desc)
        render('reject-' + kind, p, expected=1, output=protected)
        assert sha(protected.read_bytes()) == preserved_sha

    cff_input = root / 'cff.otf'
    shutil.copyfile(a.modules / 'opentype/testdata/fonts/Go-Regular.otf', cff_input)
    cff_req = root / 'cff-requirements.yaml'
    cff_req.write_text('default:\n  path: ' + json.dumps(str(cff_input)) + '\n')
    cff_fonts = root / 'cff-collected'
    _, out, _ = run('collect-cff', [root / 'bin/fontfind', 'collect', '--requirements',
                                    cff_req, '--output', cff_fonts, '--json'])
    observations['cff_collection'] = json.loads(out)
    cff_project = project('unsupported-cff', '<html><body><p>CFF font profile.</p></body></html>',
                          member_manifest=b'{"purpose":"consumer font-profile control"}', font_source=cff_fonts,
                          collection_report=observations['cff_collection'])
    render('reject-cff', cff_project, expected=1, output=protected)
    assert sha(protected.read_bytes()) == preserved_sha

    probe_dir = root / 'probe'
    dom_source = Path(__file__).parent.parent / 'p7/dom_probe.go.txt'
    shutil.copyfile(dom_source, probe_dir / 'main.go')
    dom_mod = (a.modules / 'w3c-dom/go.mod').read_text()
    dom_mod = dom_mod.replace('module github.com/npillmayer/w3c-dom', 'module p7-dom-probe')
    dom_mod = re.sub(r'=> ../([a-z0-9-]+)', lambda m: '=> ' + str(a.modules / m[1]), dom_mod)
    dom_mod += '\nrequire github.com/npillmayer/w3c-dom v0.0.0\nreplace github.com/npillmayer/w3c-dom => ' + str(a.modules / 'w3c-dom') + '\n'
    (probe_dir / 'go.mod').write_text(dom_mod)
    shutil.copyfile(a.modules / 'w3c-dom/go.sum', probe_dir / 'go.sum')
    _, out, _ = run('dom-probe', [a.go, 'run', '-mod=mod', '.', source_html], cwd=probe_dir)
    observations['dom'] = json.loads(out)
    assert observations['dom']['actual_chapter']['text_sha256'] == observations['chapter_semantics']['pre_text_sha256']
    for name in ['synthetic-relocated', 'chapter-qualified']:
        pdf = root / 'pdfs' / (name + '.pdf')
        run(name + '-qpdf', ['qpdf', '--check', pdf])
        _, out, _ = run(name + '-pdfinfo', ['pdfinfo', pdf])
        observations[name + '-pdfinfo'] = out
        run(name + '-raster', ['pdftoppm', '-scale-to', '1600', '-png', pdf, root / 'pdfs' / name])

    after = {k: inventory(v) for k, v in sources.items()}
    report['originals'] = {k: {'files': len(v['files']),
        'before': sha(json.dumps(v['files'], sort_keys=True).encode()),
        'after': sha(json.dumps(after[k], sort_keys=True).encode()),
        'unchanged': v['files'] == after[k]} for k, v in originals.items()}
    assert all(v['unchanged'] for v in report['originals'].values())
    for name, files in source_bytes.items():
        assert all(sha((a.modules / name / p).read_bytes()) == digest for p, digest in files.items()), name
    report['source_inputs_unchanged'] = True
    report['hugo_binary_unchanged'] = sha(Path(a.hugo).read_bytes()) == tools['hugo']['sha256']
    assert report['hugo_binary_unchanged']
    observations['assembly_unchanged'] = assembly_files_before == inventory(Path(assembly['artifacts']['html']).parent.parent)
    assert observations['assembly_unchanged']
    assert sha(a.mono_font.read_bytes()) == report['mono_source']['sha256']
    report['automated_checks_passed'] = True
    report['visual_review'] = 'pending; inspect every generated PDF page before declaring P7 qualified'
    report['qualified_context'] = 'Explicit local OINK replacement, dedicated pre CSS, pinned Gentium Plus/Inconsolata; temporary TySE modfile if recorded'
    report['p7_complete'] = False
    write_json(root / 'report.json', report)
    print('Report:', root / 'report.json')


if __name__ == '__main__':
    main()
