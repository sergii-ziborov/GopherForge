#!/usr/bin/env python3
"""Knowledge Decks: validate, verify and assemble the Go card corpus.

The authored source lives in GopherForge/Resources/Knowledge/Go:

  decks.json            the decks, in order (ten or more)
  cards/deck-NN.json    ten cards per deck
  boards.json           Connect the Rules boards
  traces.json           Trace the Code scenarios
  fixtures/NNN/         a standalone Go module per checked card (go.mod, main.go)
  fixtures/tNN/         fixtures for trace scenarios

  scripts/knowledge.py validate              structure, links, budgets, duplicates
  scripts/knowledge.py verify [ID ...]       run fixtures natively (Go 1.27.1)
  scripts/knowledge.py assemble              validate + verify, then write
                                             GopherForge/Resources/KnowledgeGo.json and
                                             website/src/content/knowledge-go.json
  scripts/knowledge.py report                coverage matrix (build/knowledge/coverage.md)

Fixtures run with GOTOOLCHAIN=local, GOPROXY=off, no network and a timeout.
PASS_NATIVE is a native result. It says nothing about the app's WASI runner;
KnowledgeFixtureGateTests checks that separately with the bundled compiler.
"""
import argparse, difflib, hashlib, json, os, pathlib, re, shutil, subprocess, sys, tempfile

ROOT = pathlib.Path(__file__).resolve().parents[1]
SOURCE = ROOT / 'GopherForge/Resources/Knowledge/Go'
OUTPUT = ROOT / 'GopherForge/Resources/KnowledgeGo.json'
WEB_OUTPUT = ROOT / 'website/src/content/knowledge-go.json'
WORK = ROOT / 'build/knowledge'
CACHE = WORK / 'verify-cache.json'
DEFAULT_GO = pathlib.Path.home() / 'go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.1.darwin-arm64/bin/go'
GO = os.environ.get('GO', str(DEFAULT_GO))
TOOLCHAIN = 'go1.27.1'
MODULE_GO = '1.27'
CORPUS_REVISION = '2026-12-11.1'

KINDS = {'predict', 'explain', 'debug', 'contract'}
DIFFICULTIES = {'foundation', 'intermediate', 'advanced'}
MODES = {'run', 'compile-error', 'panic', 'race', 'explain'}
STATUS = {'run': 'PASS_NATIVE', 'compile-error': 'EXPECTED_COMPILE_FAILURE', 'panic': 'EXPECTED_RUNTIME_PANIC',
          'race': 'EXPECTED_RACE_REPORT', 'explain': 'EXPLAIN_ONLY'}
DIAGRAM_KINDS = {'cells', 'table', 'stack', 'sequence', 'queue'}
OFFICIAL = ('https://go.dev/', 'https://pkg.go.dev/')
# A compile-negative fixture must fail for its intended reason, not for one of these.
INCIDENTAL = [r'declared and not used', r'imported and not used', r'syntax error', r'undefined: ', r'missing return',
              r'no required module', r'cannot find package']

LIMITS = dict(title=40, prompt=170, code_lines=12, code_line_chars=60, answer=90, why=420, fix=300,
              board_left=46, board_right=72, board_why=300)


def load(path):
    return json.loads(path.read_text())


def lesson_index():
    """Lessons of the Go course as the app's pinned catalog publishes them."""
    downloads = load(ROOT / 'GopherForge/Resources/CourseDownloads.json')
    go = next(item for item in downloads if item['id'] == 'go')
    candidates = [ROOT / 'build/Resources/CourseFixtures' / go['fileName'], ROOT / 'website/public/downloads/courses' / go['fileName']]
    pack = load(next(p for p in candidates if p.exists()))
    lessons = {}
    for unit in pack['units']:
        for lesson in unit['lessons']:
            lessons[lesson['id']] = dict(unit=unit['id'], title=lesson['title'])
    quiz_prompts = [q['prompt'] for quiz in pack['practice']['quizzes'] for q in quiz['questions'] if 'prompt' in q]
    return lessons, quiz_prompts


def load_corpus():
    decks = load(SOURCE / 'decks.json')
    cards = []
    for deck in decks:
        path = SOURCE / 'cards' / f"deck-{deck['number']:02d}.json"
        if path.exists():
            for card in load(path):
                card.setdefault('deckId', deck['id'])
                cards.append(card)
    boards = load(SOURCE / 'boards.json') if (SOURCE / 'boards.json').exists() else []
    traces = load(SOURCE / 'traces.json') if (SOURCE / 'traces.json').exists() else []
    return decks, cards, boards, traces


def card_number(card_id):
    match = re.fullmatch(r'go\.semantics\.(\d{3})', card_id)
    return int(match.group(1)) if match else None


def validate_diagram(where, diagram, errors):
    if diagram is None:
        return
    if diagram.get('kind') not in DIAGRAM_KINDS:
        errors.append(f'{where}: diagram kind must be one of {sorted(DIAGRAM_KINDS)}')
    if not diagram.get('summary'):
        errors.append(f'{where}: diagram needs a text summary for VoiceOver and the web')
    kind = diagram.get('kind')
    if kind == 'cells' and not diagram.get('cells'):
        errors.append(f'{where}: cells diagram without cells')
    if kind == 'cells':
        count = len(diagram.get('cells', []))
        for span in diagram.get('spans', []):
            if not (0 <= span.get('from', -1) <= span.get('to', -1) <= count) or span.get('cap', span.get('to', 0)) < span.get('to', 0) - span.get('from', 0):
                errors.append(f'{where}: span {span} does not fit {count} cells')
    if kind == 'table' and not (diagram.get('columns') and diagram.get('rows')):
        errors.append(f'{where}: table diagram needs columns and rows')
    if kind == 'table':
        width = len(diagram.get('columns', []))
        for row in diagram.get('rows', []):
            if len(row.get('values', [])) != width - 1:
                errors.append(f'{where}: table row {row.get("label")} needs {width - 1} values')
    if kind in ('stack', 'sequence', 'queue') and not diagram.get('items'):
        errors.append(f'{where}: {kind} diagram without items')


def validate(quiet=False, partial=False):
    errors, warnings = [], []
    lessons, quiz_prompts = lesson_index()
    decks, cards, boards, traces = load_corpus()

    if len(decks) < 10 or [d['number'] for d in decks] != list(range(1, len(decks) + 1)):
        errors.append('decks.json must list decks 1…N in order (N >= 10)')
    if len({d['id'] for d in decks}) != len(decks):
        errors.append('deck IDs are not unique')
    deck_by_id = {d['id']: d for d in decks}

    ids = [c.get('id') for c in cards]
    if len(set(ids)) != len(ids):
        errors.append('card IDs are not unique')
    expected = [f'go.semantics.{n:03d}' for n in range(1, len(decks) * 10 + 1)]
    if sorted(ids) != expected and not partial:
        missing = sorted(set(expected) - set(ids))
        extra = sorted(set(ids) - set(expected))
        errors.append(f'expected exactly go.semantics.001…{len(decks) * 10:03d}; missing {missing[:12]}{"…" if len(missing) > 12 else ""} extra {extra}')

    fronts = {}
    for card in cards:
        cid = card.get('id', '?')
        number = card_number(cid) or 0
        deck = deck_by_id.get(card.get('deckId'))
        if not deck:
            errors.append(f'{cid}: unknown deck {card.get("deckId")}')
        elif not (deck['number'] - 1) * 10 < number <= deck['number'] * 10:
            errors.append(f'{cid}: belongs in deck {(number - 1) // 10 + 1}, not {deck["number"]}')
        for field in ('title', 'conceptId', 'unitId', 'primaryLessonId', 'kind', 'difficulty', 'front', 'back', 'references', 'check'):
            if field not in card:
                errors.append(f'{cid}: missing {field}')
        if card.get('kind') not in KINDS:
            errors.append(f'{cid}: kind {card.get("kind")} not in {sorted(KINDS)}')
        if card.get('difficulty') not in DIFFICULTIES:
            errors.append(f'{cid}: difficulty {card.get("difficulty")} not in {sorted(DIFFICULTIES)}')
        if not isinstance(card.get('revision', 1), int) or card.get('revision', 1) < 1:
            errors.append(f'{cid}: revision must be a positive integer')
        primary = card.get('primaryLessonId')
        if primary not in lessons:
            errors.append(f'{cid}: primary lesson {primary} does not exist in the Go course')
        elif lessons[primary]['unit'] != card.get('unitId'):
            errors.append(f'{cid}: unitId {card.get("unitId")} but {primary} is in {lessons[primary]["unit"]}')
        for related in card.get('relatedLessonIds', []):
            if related not in lessons:
                errors.append(f'{cid}: related lesson {related} does not exist')
            if related == primary:
                errors.append(f'{cid}: related lessons repeat the primary lesson')
        refs = card.get('references', [])
        if not refs:
            errors.append(f'{cid}: needs at least one official reference')
        for ref in refs:
            if not ref.startswith(OFFICIAL) or ref.rstrip('/') in ('https://go.dev', 'https://pkg.go.dev'):
                errors.append(f'{cid}: reference {ref} must be a precise go.dev or pkg.go.dev page')
        title = card.get('title', '')
        if len(title) > LIMITS['title']:
            errors.append(f'{cid}: title is {len(title)} characters (max {LIMITS["title"]})')
        front, back = card.get('front', {}), card.get('back', {})
        prompt = front.get('prompt', '')
        if not prompt or len(prompt) > LIMITS['prompt']:
            errors.append(f'{cid}: front prompt must be 1…{LIMITS["prompt"]} characters (is {len(prompt)})')
        code = front.get('code')
        if code is not None:
            lines = code.split('\n')
            if len(lines) > LIMITS['code_lines']:
                errors.append(f'{cid}: front code has {len(lines)} lines (max {LIMITS["code_lines"]})')
            for line in lines:
                if len(line.expandtabs(4)) > LIMITS['code_line_chars']:
                    errors.append(f'{cid}: code line longer than {LIMITS["code_line_chars"]}: {line!r}')
            if '\t' in code:
                errors.append(f'{cid}: front code uses tabs; indent with four spaces so it renders identically everywhere')
        answer, why = back.get('answer', ''), back.get('why', '')
        if not answer or len(answer) > LIMITS['answer']:
            errors.append(f'{cid}: back answer must be 1…{LIMITS["answer"]} characters (is {len(answer)})')
        if not why or len(why) > LIMITS['why']:
            errors.append(f'{cid}: back why must be 1…{LIMITS["why"]} characters (is {len(why)})')
        if back.get('fix') and len(back['fix']) > LIMITS['fix']:
            errors.append(f'{cid}: back fix is longer than {LIMITS["fix"]} characters')
        if answer and answer.lower() in prompt.lower() and len(answer) > 3:
            warnings.append(f'{cid}: the answer text appears in the prompt')
        validate_diagram(cid, back.get('diagram'), errors)
        for other in card.get('compare', []):
            if other not in expected:
                errors.append(f'{cid}: compare target {other} is not a card')
        key = re.sub(r'\s+', ' ', (prompt + ' ' + (code or '')).lower()).strip()
        for other_id, other_key in fronts.items():
            ratio = difflib.SequenceMatcher(None, key, other_key).ratio()
            if ratio > 0.93:
                errors.append(f'{cid}: front is a near-duplicate of {other_id} ({ratio:.2f})')
        fronts[cid] = key
        for quiz in quiz_prompts:
            if difflib.SequenceMatcher(None, prompt.lower(), quiz.lower()).ratio() > 0.9:
                warnings.append(f'{cid}: front prompt is close to an existing quiz question: {quiz!r}')

        check = card.get('check', {})
        mode = check.get('mode')
        if mode not in MODES:
            errors.append(f'{cid}: check mode {mode} not in {sorted(MODES)}')
            continue
        fixture = SOURCE / 'fixtures' / f'{number:03d}'
        if mode == 'explain':
            if not check.get('reason'):
                errors.append(f'{cid}: an explain-only card states why it has no fixture')
            if card.get('app') == 'run':
                errors.append(f'{cid}: an explain-only card cannot offer Try in Playground')
        else:
            if not (fixture / 'main.go').exists() or not (fixture / 'go.mod').exists():
                errors.append(f'{cid}: missing fixture {fixture.relative_to(ROOT)}/main.go and go.mod')
            if mode == 'run' and not (('stdout' in check) ^ ('stdoutOneOf' in check)):
                errors.append(f'{cid}: a run check needs exactly one of stdout or stdoutOneOf')
            if mode in ('compile-error', 'panic') and not check.get('match'):
                errors.append(f'{cid}: a {mode} check needs a match pattern')
            if mode == 'compile-error' and not check.get('category'):
                errors.append(f'{cid}: a compile-error check needs a semantic category')
        app = card.get('app', 'none')
        if app not in ('run', 'native-only', 'none'):
            errors.append(f'{cid}: app must be run, native-only or none')
        if app == 'run' and mode not in ('run', 'compile-error', 'panic'):
            errors.append(f'{cid}: Try in Playground needs a fixture the app can build: run, compile-error or panic')
        if app == 'native-only' and not card.get('nativeOnlyReason'):
            errors.append(f'{cid}: native-only needs nativeOnlyReason')
        for extra in check.get('contrasts', []):
            if not (fixture / extra['dir'] / 'main.go').exists():
                errors.append(f'{cid}: contrast fixture {extra["dir"]} is missing')
        for version in check.get('languageChecks', []):
            if not re.fullmatch(r'1\.\d+', version.get('go', '')):
                errors.append(f'{cid}: languageChecks go must look like 1.26')

    card_by_id = {c['id']: c for c in cards if 'id' in c}
    validate_boards(boards, card_by_id, errors, warnings)
    validate_traces(traces, card_by_id, lessons, errors)

    if not quiet:
        for warning in warnings:
            print('warning:', warning)
        for error in errors:
            print('error:', error)
        print(f'{len(cards)} cards, {len(boards)} boards, {len(traces)} traces: {len(errors)} errors, {len(warnings)} warnings')
    return errors, warnings


def validate_boards(boards, cards, errors, warnings):
    if not boards:
        return
    ids = [b['id'] for b in boards]
    if ids != [f'M{n:02d}' for n in range(1, len(boards) + 1)]:
        errors.append('boards must be M01, M02, … in order')
    pair_ids = set()
    for board in boards:
        bid = board['id']
        pairs = board.get('pairs', [])
        if not 4 <= len(pairs) <= 5:
            errors.append(f'{bid}: a board has 4–5 pairs')
        lefts = [p['left'].strip().lower() for p in pairs]
        rights = [p['right'].strip().lower() for p in pairs]
        if len(set(lefts)) != len(lefts) or len(set(rights)) != len(rights):
            errors.append(f'{bid}: two tiles on one side read the same')
        lengths = [len(p['right']) for p in pairs]
        if lengths and max(lengths) > 2.4 * max(1, min(lengths)):
            warnings.append(f'{bid}: right-tile lengths vary a lot, which can give answers away')
        for pair in pairs:
            pid = pair.get('id')
            if pid in pair_ids:
                errors.append(f'{bid}: pair ID {pid} repeats')
            pair_ids.add(pid)
            if not pid or not pid.startswith(bid + '.'):
                errors.append(f'{bid}: pair IDs look like {bid}.1')
            if pair.get('cardId') not in cards:
                errors.append(f'{pid}: card {pair.get("cardId")} does not exist')
            if len(pair.get('left', '')) > LIMITS['board_left']:
                errors.append(f'{pid}: left tile is {len(pair["left"])} characters (max {LIMITS["board_left"]})')
            if len(pair.get('right', '')) > LIMITS['board_right']:
                errors.append(f'{pid}: right tile is {len(pair["right"])} characters (max {LIMITS["board_right"]})')
            if not pair.get('why') or len(pair['why']) > LIMITS['board_why']:
                errors.append(f'{pid}: why must be 1…{LIMITS["board_why"]} characters')
            if 'alsoAccepts' in pair:
                errors.append(f'{pid}: boards must have one solution; rewrite the pair instead of accepting two answers')


def validate_traces(traces, cards, lessons, errors):
    if not traces:
        return
    ids = [t['id'] for t in traces]
    if ids != [f'T{n:02d}' for n in range(1, len(traces) + 1)]:
        errors.append('traces must be T01, T02, … in order')
    for trace in traces:
        tid = trace['id']
        for cid in trace.get('cardIds', []):
            if cid not in cards:
                errors.append(f'{tid}: card {cid} does not exist')
        if trace.get('primaryLessonId') not in lessons:
            errors.append(f'{tid}: primary lesson {trace.get("primaryLessonId")} does not exist')
        lines = trace.get('code', [])
        if not 3 <= len(lines) <= 16:
            errors.append(f'{tid}: code has {len(lines)} lines (3–16)')
        inputs = trace.get('inputs', [])
        if len(inputs) < 2:
            errors.append(f'{tid}: needs a default input and at least one variant')
        for variant in inputs:
            steps = variant.get('steps', [])
            if not steps:
                errors.append(f'{tid}/{variant.get("id")}: no steps')
            for index, step in enumerate(steps):
                if not 1 <= step.get('line', 0) <= len(variant.get('code', lines)):
                    errors.append(f'{tid}/{variant.get("id")} step {index}: line out of range')
                for panel in step.get('state', []):
                    validate_diagram(f'{tid}/{variant.get("id")} step {index}', panel, errors)
            checkpoints = variant.get('checkpoints', [])
            if not 2 <= len(checkpoints) <= 4:
                errors.append(f'{tid}/{variant.get("id")}: 2–4 checkpoints')
            for checkpoint in checkpoints:
                where = f'{tid}/{variant.get("id")}/{checkpoint.get("id")}'
                if not 0 <= checkpoint.get('afterStep', -1) < len(steps):
                    errors.append(f'{where}: afterStep out of range')
                if checkpoint.get('kind') == 'choice':
                    options = {o['id'] for o in checkpoint.get('options', [])}
                    correct = set(checkpoint.get('correct', []))
                    if not correct or not correct <= options or len(options) < 2:
                        errors.append(f'{where}: choice needs options and a non-empty correct subset')
                    for option in checkpoint.get('options', []):
                        if option['id'] not in correct and not option.get('whyNot'):
                            errors.append(f'{where}: wrong option {option["id"]} needs whyNot')
                elif checkpoint.get('kind') == 'order':
                    tokens = {t['id'] for t in checkpoint.get('tokens', [])}
                    if not 3 <= len(tokens) <= 5:
                        errors.append(f'{where}: order needs 3–5 tokens')
                    for rule in checkpoint.get('constraints', []):
                        if rule.get('before') not in tokens or rule.get('after') not in tokens or not rule.get('reason'):
                            errors.append(f'{where}: constraint {rule} must name two tokens and a reason')
                    if not has_linearization(tokens, checkpoint.get('constraints', [])):
                        errors.append(f'{where}: constraints admit no valid order')
                else:
                    errors.append(f'{where}: kind must be choice or order')
                if not checkpoint.get('explanation'):
                    errors.append(f'{where}: needs an explanation')
        fixture = trace.get('fixture')
        if fixture and not (SOURCE / 'fixtures' / fixture / 'main.go').exists():
            errors.append(f'{tid}: fixture {fixture} is missing')


def has_linearization(tokens, constraints):
    remaining = set(tokens)
    edges = [(c['before'], c['after']) for c in constraints]
    while remaining:
        free = [t for t in remaining if not any(after == t and before in remaining for before, after in edges)]
        if not free:
            return False
        remaining.discard(free[0])
    return True


# MARK: - Running fixtures

def go_env(cache_dir):
    env = os.environ.copy()
    env.update(GOTOOLCHAIN='local', GOPROXY='off', GOFLAGS='-mod=mod', GOSUMDB='off', GONOSUMDB='*',
               CGO_ENABLED='0', GOCACHE=str(cache_dir / 'gocache'), GOPATH=str(cache_dir / 'gopath'),
               GOWORK='off', HOME=str(cache_dir))
    env.pop('GOROOT', None)
    return env


def run_go(directory, args, env, timeout=120):
    try:
        done = subprocess.run([GO, *args], cwd=directory, env=env, capture_output=True, text=True, timeout=timeout)
        return done.returncode, done.stdout, done.stderr
    except subprocess.TimeoutExpired as expired:
        return 'timeout', expired.stdout or '', expired.stderr or ''


def evaluate(directory, check, env):
    """Returns (ok, detail) for one fixture directory and one check."""
    mode = check['mode']
    if mode == 'run':
        code, out, err = run_go(directory, ['run', '.'], env)
        if code != 0:
            return False, f'expected a clean run, got exit {code}: {err.strip()[:600]}'
        allowed = check['stdoutOneOf'] if 'stdoutOneOf' in check else [check['stdout']]
        if out not in allowed:
            return False, f'stdout {out!r} is not one of {allowed!r}'
        return True, out
    if mode == 'compile-error':
        code, out, err = run_go(directory, ['vet', '.'] if check.get('vet') else ['build', '-o', os.devnull, '.'], env)
        if code == 0:
            return False, 'expected a compile error, but it built'
        lines = [l for l in err.splitlines() if re.search(r'\.go:\d+:\d+: ', l)]
        if not lines:
            return False, f'no compiler diagnostic: {err.strip()[:600]}'
        for line in lines:
            if any(re.search(p, line) for p in INCIDENTAL):
                return False, f'fails for an incidental reason: {line}'
            if not re.search(check['match'], line):
                return False, f'diagnostic does not match {check["match"]!r}: {line}'
        return True, lines[0]
    if mode == 'panic':
        code, out, err = run_go(directory, ['run', '.'], env)
        if code == 0 or 'panic: ' not in err and 'fatal error: ' not in err:
            return False, f'expected a panic, got exit {code}: {err.strip()[:600]}'
        if not re.search(check['match'], err):
            return False, f'panic does not match {check["match"]!r}: {err.strip()[:600]}'
        if 'stdout' in check and out != check['stdout']:
            return False, f'stdout before the panic {out!r} != {check["stdout"]!r}'
        return True, err.strip().splitlines()[0]
    if mode == 'race':
        race_env = dict(env, CGO_ENABLED='1')
        for attempt in range(5):
            code, out, err = run_go(directory, ['run', '-race', '.'], race_env)
            if 'WARNING: DATA RACE' in err:
                return True, 'race detector reported the race'
        return False, f'race detector did not report a race in 5 runs: {err.strip()[:400]}'
    return True, 'explain only'


def with_go_directive(source, version, destination):
    shutil.copytree(source, destination)
    mod = destination / 'go.mod'
    mod.write_text(re.sub(r'(?m)^go \S+$', f'go {version}', mod.read_text()))
    return destination


def fixture_digest(path, check):
    h = hashlib.sha256(json.dumps(check, sort_keys=True).encode() + GO.encode())
    if path.exists():
        for file in sorted(path.rglob('*')):
            if file.is_file():
                h.update(str(file.relative_to(path)).encode() + b'\0' + file.read_bytes())
    return h.hexdigest()


def verify_one(card, env, scratch):
    number = card_number(card['id'])
    check = card['check']
    fixture = SOURCE / 'fixtures' / f'{number:03d}'
    if check['mode'] == 'explain':
        return dict(status='EXPLAIN_ONLY', ok=True, detail=check.get('reason', ''))
    results = []
    ok, detail = evaluate(fixture, check, env)
    results.append(('main', ok, detail))
    mod = (fixture / 'go.mod').read_text()
    module_go = re.search(r'(?m)^go (\S+)$', mod).group(1)
    for version in check.get('languageChecks', []):
        copy = with_go_directive(fixture, version['go'], scratch / f'{number:03d}-go{version["go"]}')
        for stale in copy.iterdir():
            if stale.is_dir():
                shutil.rmtree(stale)
        v_ok, v_detail = evaluate(copy, version['check'], env)
        results.append((f'go {version["go"]}', v_ok, v_detail))
    for contrast in check.get('contrasts', []):
        c_ok, c_detail = evaluate(fixture / contrast['dir'], contrast['check'], env)
        results.append((contrast['dir'], c_ok, c_detail))
    passed = all(r[1] for r in results)
    return dict(status=STATUS[check['mode']] if passed else 'FAIL', ok=passed, moduleGo=module_go,
                detail=' | '.join(f'{name}: {"ok" if r_ok else "FAIL"} {d}' for name, r_ok, d in results))


def verify(only=None, quiet=False):
    WORK.mkdir(parents=True, exist_ok=True)
    try:
        cache = load(CACHE) if CACHE.exists() else {}
    except ValueError:
        cache = {}
    _, cards, _, traces = load_corpus()
    env = go_env(WORK)
    results = {}
    with tempfile.TemporaryDirectory() as tmp:
        scratch = pathlib.Path(tmp)
        for card in sorted(cards, key=lambda c: c['id']):
            if only and card['id'] not in only and card['id'][-3:] not in only:
                continue
            number = card_number(card['id'])
            digest = fixture_digest(SOURCE / 'fixtures' / f'{number:03d}', card.get('check'))
            if cache.get(card['id'], {}).get('digest') == digest and cache[card['id']]['ok']:
                results[card['id']] = cache[card['id']]
            else:
                result = verify_one(card, env, scratch)
                result['digest'] = digest
                results[card['id']] = result
                cache[card['id']] = result
            if not quiet:
                r = results[card['id']]
                print(f"{card['id']}  {r['status']:<26} {r['detail'][:150]}")
        for trace in traces:
            if only and trace['id'] not in only:
                continue
            for item in trace.get('fixtureChecks', []):
                directory = SOURCE / 'fixtures' / item['dir']
                key = f"{trace['id']}:{item['dir']}"
                digest = fixture_digest(directory, item['check'])
                if cache.get(key, {}).get('digest') == digest and cache[key]['ok']:
                    result = cache[key]
                else:
                    ok, detail = evaluate(directory, item['check'], env)
                    result = dict(status=STATUS[item['check']['mode']] if ok else 'FAIL', ok=ok, detail=detail, digest=digest)
                    cache[key] = result
                results[key] = result
                if not quiet:
                    print(f"{key:<18} {result['status']:<26} {result['detail'][:150]}")
    CACHE.write_text(json.dumps(cache, indent=1, sort_keys=True))
    failed = [k for k, r in results.items() if not r['ok']]
    if not quiet:
        print(f'{len(results) - len(failed)} passed, {len(failed)} failed')
    return results, failed


# MARK: - Assembly

def assemble(draft=False):
    """Writes the shipped document. --draft (development builds only) keeps the
    cards that pass so far and never replaces a complete corpus check."""
    errors, _ = validate(partial=draft)
    if errors and not draft:
        raise SystemExit('validation failed; nothing written')
    results, failed = verify(quiet=True)
    if failed and not draft:
        raise SystemExit(f'fixtures failed: {failed}')
    decks, cards, boards, traces = load_corpus()
    if draft:
        bad = {e.split(':')[0] for e in errors}
        cards = [c for c in cards if results.get(c['id'], {}).get('ok') and c['id'] not in bad]
        known = {c['id'] for c in cards}
        boards = [dict(b, pairs=[p for p in b['pairs'] if p['cardId'] in known]) for b in boards]
        boards = [b for b in boards if len(b['pairs']) >= 3]
        traces = [t for t in traces if t['id'] not in bad]
        print(f'DRAFT: {len(cards)} cards, {len(boards)} boards, {len(traces)} traces')
    out_cards = []
    for card in sorted(cards, key=lambda c: c['id']):
        number = card_number(card['id'])
        check = card['check']
        fixture = SOURCE / 'fixtures' / f'{number:03d}'
        result = results[card['id']]
        item = dict(id=card['id'], revision=card.get('revision', 1), deckId=card['deckId'], title=card['title'],
                    conceptId=card['conceptId'], courseId='go', unitId=card['unitId'],
                    primaryLessonId=card['primaryLessonId'], relatedLessonIds=card.get('relatedLessonIds', []),
                    kind=card['kind'], difficulty=card['difficulty'], front=card['front'], back=card['back'],
                    compare=card.get('compare', []), references=card['references'],
                    executionMode=check['mode'], verification=result['status'],
                    moduleGo=result.get('moduleGo', MODULE_GO), app=card.get('app', 'none'))
        if card.get('nativeOnlyReason'):
            item['nativeOnlyReason'] = card['nativeOnlyReason']
        if check['mode'] == 'explain':
            item['explainReason'] = check['reason']
        if card.get('versionNote'):
            item['versionNote'] = card['versionNote']
        if (fixture / 'main.go').exists():
            item['program'] = (fixture / 'main.go').read_text()
            if check['mode'] == 'run':
                item['expectedOutput'] = check.get('stdout', check.get('stdoutOneOf', [''])[0])
                if 'stdoutOneOf' in check:
                    item['acceptedOutputs'] = check['stdoutOneOf']
        out_cards.append(item)
    document = dict(schemaVersion=1, courseId='go', revision=CORPUS_REVISION, toolchain=TOOLCHAIN,
                    decks=decks, cards=out_cards, boards=boards, traces=[strip_trace(t) for t in traces])
    encoded = json.dumps(document, indent=1, ensure_ascii=False, sort_keys=True) + '\n'
    OUTPUT.write_text(encoded)
    WEB_OUTPUT.write_text(encoded)
    report(results)
    print(f'wrote {OUTPUT.relative_to(ROOT)} and {WEB_OUTPUT.relative_to(ROOT)} ({len(encoded):,} bytes)')


def strip_trace(trace):
    copy = {k: v for k, v in trace.items() if k != 'fixtureChecks'}
    for item in trace.get('fixtureChecks', []):
        if item.get('playground'):
            copy['program'] = (SOURCE / 'fixtures' / item['dir'] / 'main.go').read_text()
    return copy


def report(results=None):
    if results is None:
        results = load(CACHE) if CACHE.exists() else {}
    decks, cards, boards, traces = load_corpus()
    lines = ['| Card | Deck | Primary lesson | Check | Status | App | Reference |', '|---|---|---|---|---|---|---|']
    for card in sorted(cards, key=lambda c: c['id']):
        r = results.get(card['id'], {})
        lines.append(f"| {card['id']} | {card['deckId']} | {card['primaryLessonId']} | {card['check']['mode']} | "
                     f"{r.get('status', 'NOT RUN')} | {card.get('app', 'none')} | {card['references'][0]} |")
    lines += ['', f'Boards: {", ".join(b["id"] for b in boards)} ({sum(len(b["pairs"]) for b in boards)} pairs)',
              f'Traces: {", ".join(t["id"] for t in traces)}', f'Toolchain: {TOOLCHAIN}']
    WORK.mkdir(parents=True, exist_ok=True)
    (WORK / 'coverage.md').write_text('\n'.join(lines) + '\n')
    print(f'coverage matrix: {(WORK / "coverage.md").relative_to(ROOT)}')


def check_references():
    """Fetches each official page once and confirms every #anchor exists on it."""
    _, cards, _, _ = load_corpus()
    decks = load(SOURCE / 'decks.json')
    wanted = {}
    for ref in [r for c in cards for r in c['references']] + [r for d in decks for r in d['references']]:
        page, _, anchor = ref.partition('#')
        wanted.setdefault(page, set()).add(anchor)
    problems = []
    for page, anchors in sorted(wanted.items()):
        done = subprocess.run(['curl', '-sfL', '--max-time', '30', '-A', 'knowledge-reference-check', page],
                              capture_output=True, text=True)
        if done.returncode != 0:
            problems.append(f'{page}: curl exit {done.returncode}')
            continue
        html = done.stdout
        for anchor in sorted(a for a in anchors if a):
            if not re.search(r'(id|name)="' + re.escape(anchor) + r'"', html):
                problems.append(f'{page}#{anchor}: anchor not found')
    for problem in problems:
        print('reference:', problem)
    print(f'{sum(len(a) for a in wanted.values())} references on {len(wanted)} pages: {len(problems)} problems')
    return problems


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('command', choices=['validate', 'verify', 'assemble', 'report', 'references'])
    parser.add_argument('ids', nargs='*')
    parser.add_argument('--partial', action='store_true', help='skip the card count while decks are being written')
    parser.add_argument('--draft', action='store_true', help='assemble only what passes, for development builds')
    args = parser.parse_args()
    if args.command == 'validate':
        errors, _ = validate(partial=args.partial)
        raise SystemExit(1 if errors else 0)
    if args.command == 'verify':
        _, failed = verify(set(args.ids) or None)
        raise SystemExit(1 if failed else 0)
    if args.command == 'assemble':
        assemble(draft=args.draft)
    if args.command == 'report':
        report()
    if args.command == 'references':
        raise SystemExit(1 if check_references() else 0)


if __name__ == '__main__':
    main()
