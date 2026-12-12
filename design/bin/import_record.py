#!/usr/bin/env python3
"""Throwaway: move Ledger's own design record from design/ (Fumi's script's format) into .ledger/.

Usage: import_record.py REPO

- merges design/record/{experiments,findings,decisions,questions}.jsonl into .ledger/record.jsonl,
  ordered by date, then by the old script's replay order (experiments, findings, decisions, questions),
  then by line;
- renumbers questions from B<n>/C<n> to Q<n>, in that order, and rewrites every mention: id fields,
  relies_on/related/part_of/ids/decisions, and prose in entries, pages and session files;
- C questions get "for": "Claude" explicitly (the old default for C; Ledger's default is the owner);
- a "replaces" with no reason gets the reason given in REASONS (Ledger requires one);
- the old "ledger" provenance field becomes "origin"; renumbered questions and answers keep their old id in origin;
- moves sessions/, research/, product.md, plan.md, glossary.md, spec.md into .ledger/.
"""
import json
import os
import re
import shutil
import subprocess
import sys

ORDER = ['experiments', 'findings', 'decisions', 'questions']
# D31 replaces D30, Claude's call, after Lee said "no" to it (sessions/2026-12-11.md#ledger-knows-nothing-of-workflows).
REASONS = {'D31': 'was-wrong'}
# Where origin is allowed, per spec.md's table.
ORIGIN_OK = {'decision', 'question', 'answer', 'finding'}
# Ledger's line order (spec.md, Writing).
KEY_ORDER = ('type id date by said area ids for title text question method status prediction rule results known how '
             'command result why rules_out alternatives grounds replaces updates reason relies_on part_of decision '
             'decisions dropped sources evidence agreed related cites product_wide origin').split()
ID_FIELDS_LIST = ['ids', 'relies_on', 'related', 'decisions', 'replaces', 'updates', 'sources']
ID_FIELDS_ONE = ['id', 'decision', 'part_of']
PROSE = ['text', 'title', 'why', 'question', 'method', 'results', 'how', 'result', 'dropped', 'prediction', 'rule']


def main(repo):
    design = os.path.join(repo, 'design')
    dest = os.path.join(repo, '.ledger')
    rows = []
    for rank, name in enumerate(ORDER):
        p = os.path.join(design, 'record', name + '.jsonl')
        if not os.path.exists(p):
            continue
        for n, line in enumerate(open(p, encoding='utf-8'), 1):
            if line.strip():
                rows.append((json.loads(line)['date'], rank, n, json.loads(line)))
    rows.sort(key=lambda r: r[:3])
    entries = [r[3] for r in rows]

    # Question ids, in the merged log's order.
    renum = {}
    for e in entries:
        if e['type'] == 'question':
            renum[e['id']] = f'Q{len(renum) + 1}'
    qre = re.compile(r'\b[BC]\d+\b')

    def sub_id(i):
        return renum.get(i, i)

    def sub_text(s):
        return qre.sub(lambda m: renum.get(m.group(0), m.group(0)), s)

    out = []
    for e in entries:
        e = dict(e)
        old_id = e.get('id')
        for f in ID_FIELDS_ONE:
            if f in e:
                e[f] = sub_id(e[f])
        for f in ID_FIELDS_LIST:
            if f in e:
                e[f] = [sub_id(i) for i in e[f]]
        for f in PROSE:
            if isinstance(e.get(f), str):
                e[f] = sub_text(e[f])
        if e['type'] == 'question' and old_id[0] == 'C' and 'for' not in e:
            e['for'] = 'Claude'
        if e['type'] == 'decision' and e.get('replaces') and not e.get('reason'):
            e['reason'] = REASONS[e['id']]
        origin = {}
        if 'ledger' in e:
            origin['ledger'] = e.pop('ledger')
        if old_id in renum and e['type'] in ('question', 'answer'):
            origin['was'] = old_id
        if origin:
            if e['type'] not in ORIGIN_OK:
                sys.exit(f'{old_id} {e["type"]}: origin not allowed, would lose {origin}')
            e['origin'] = origin
        e = {k: e[k] for k in KEY_ORDER if k in e} | {k: v for k, v in e.items() if k not in KEY_ORDER}
        out.append(e)

    os.makedirs(dest, exist_ok=True)
    with open(os.path.join(dest, 'record.jsonl'), 'w', encoding='utf-8') as f:
        for e in out:
            f.write(json.dumps(e, ensure_ascii=False, separators=(',', ':')) + '\n')

    # Move the files with git, replacing init's empty ones.
    def git(*a):
        subprocess.run(['git', '-C', repo, *a], check=True)

    for d in ('sessions', 'research'):
        target = os.path.join(dest, d)
        if os.path.isdir(target) and not os.listdir(target):
            os.rmdir(target)
        git('mv', f'design/{d}', f'.ledger/{d}')
    for page in ('product.md', 'plan.md', 'glossary.md', 'spec.md'):
        t = os.path.join(dest, page)
        if os.path.exists(t):
            os.remove(t)
        git('mv', f'design/{page}', f'.ledger/{page}')

    # Rewrite question ids in the pages, session files and CLAUDE.md.
    texts = [os.path.join(dest, p) for p in ('product.md', 'plan.md', 'glossary.md', 'spec.md')]
    texts += [os.path.join(dest, 'sessions', n) for n in os.listdir(os.path.join(dest, 'sessions'))]
    texts += [os.path.join(repo, 'CLAUDE.md')]
    for p in texts:
        s = open(p, encoding='utf-8').read()
        t = sub_text(s)
        if t != s:
            open(p, 'w', encoding='utf-8').write(t)
            print('rewrote ids in', os.path.relpath(p, repo))
    print(f'{len(out)} entries; questions renumbered: {renum}')


if __name__ == '__main__':
    main(sys.argv[1])
