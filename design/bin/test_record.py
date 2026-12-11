"""Tests for bin/record. Run from design/: python3 bin/test_record.py"""
import contextlib
import importlib.machinery
import io
import importlib.util
import json
import os
import shutil
import subprocess
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
_spec = importlib.util.spec_from_loader('record', importlib.machinery.SourceFileLoader('record', os.path.join(HERE, 'record')))
record = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(record)

SESSION = '# 1 Dec 2026\n\n## The iPad key\n\nTalk.\n'
SAID = 'sessions/2026-12-01.md#the-ipad-key'


def dec(**kw):
    e = {'type': 'decision', 'by': 'Lee', 'said': SAID, 'area': 'ipad', 'title': 't', 'text': 'x'}
    e.update(kw)
    return e


def exp(**kw):
    e = {'type': 'experiment', 'by': 'Claude', 'said': SAID, 'area': 'ipad', 'title': 'Media keys',
         'question': 'Do the media keys reach Fumi hidden?', 'method': 'Logged each press.', 'status': 'planned'}
    e.update(kw)
    return e


def finding(**kw):
    e = {'type': 'finding', 'by': 'Claude', 'said': SAID, 'area': 'ipad', 'text': 'Media keys reach Fumi hidden.'}
    e.update(kw)
    return e


class HookTest(unittest.TestCase):
    """The hook scripts themselves, run by git in a throwaway repository holding a copy of the record."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.base = self.tmp.name
        self.root = os.path.join(self.base, 'design')
        for d in ('record', 'sessions', 'bin'):
            os.makedirs(os.path.join(self.root, d))
        shutil.copy(os.path.join(HERE, 'record'), os.path.join(self.root, 'bin', 'record'))
        shutil.copytree(os.path.join(os.path.dirname(os.path.dirname(HERE)), '.githooks'), os.path.join(self.base, '.githooks'))
        with open(os.path.join(self.root, 'sessions', '2026-12-01.md'), 'w') as f:
            f.write(SESSION)
        self.rec = record.Record(self.root)
        self.run_git('init', '-q', '-b', 'main')
        for k, v in (('user.name', 't'), ('user.email', 't@t'), ('commit.gpgsign', 'false'),
                     ('core.hooksPath', '.githooks')):
            self.run_git('config', k, v)
        self.rec.add(dec(text='shared'))
        self.commit()
        self.run_git('update-ref', 'refs/remotes/origin/main', 'HEAD')

    def tearDown(self):
        self.tmp.cleanup()

    def run_git(self, *args, stdin=None):
        return subprocess.run(['git', '-C', self.base, *args], capture_output=True, text=True, input=stdin)

    def commit(self, *flags):
        self.run_git('add', '-A')
        r = self.run_git('commit', '-qm', 'x', *flags)
        self.assertEqual(r.returncode, 0, r.stderr)
        return self.run_git('rev-parse', 'HEAD').stdout.strip()

    def break_record(self):
        """Commits a rewrite of committed record text, past the hooks."""
        p = os.path.join(self.root, 'record', 'decisions.jsonl')
        with open(p) as f:
            text = f.read()
        with open(p, 'w') as f:
            f.write(text.replace('shared', 'changed'))
        return self.commit('--no-verify')

    def pre_push(self, *lines):
        stdin = ''.join(f'{ref} {sha} {ref} {"0" * 40}\n' for ref, sha in lines)
        return subprocess.run([os.path.join(self.base, '.githooks', 'pre-push')], cwd=self.base,
                              capture_output=True, text=True, input=stdin)

    def test_pre_push_skips_a_deleted_ref(self):
        self.assertEqual(self.pre_push(('refs/heads/gone', '0' * 40)).returncode, 0)

    def test_pre_push_checks_every_ref_and_names_the_one_that_fails(self):
        good = self.run_git('rev-parse', 'HEAD').stdout.strip()
        self.run_git('checkout', '-q', '-b', 'bad')
        bad = self.break_record()
        r = self.pre_push(('refs/heads/main', good), ('refs/heads/bad', bad))
        self.assertEqual(r.returncode, 1)
        self.assertIn('refs/heads/bad', r.stderr)
        self.assertNotIn('refs/heads/main', r.stderr)
        self.assertEqual(self.pre_push(('refs/heads/main', good)).returncode, 0)

    def test_pre_merge_commit_refuses_a_bad_clean_merge(self):
        self.run_git('checkout', '-q', '-b', 'feature')
        self.break_record()
        self.run_git('checkout', '-q', 'main')
        with open(os.path.join(self.root, 'sessions', '2026-12-02.md'), 'w') as f:
            f.write('# 2 Dec 2026\n\n## More\n')
        self.commit()
        self.run_git('checkout', '-q', 'feature')
        before = self.run_git('rev-parse', 'HEAD').stdout
        r = self.run_git('merge', '--no-edit', 'main')
        self.assertNotEqual(r.returncode, 0)
        self.assertIn('only ever added to', r.stderr + r.stdout)
        self.assertEqual(self.run_git('rev-parse', 'HEAD').stdout, before)
        self.run_git('merge', '--abort')


class RecordTest(unittest.TestCase):
    def setUp(self):
        # The record sits in design/, a folder of the repository, as Fumi's does.
        self.tmp = tempfile.TemporaryDirectory()
        self.base = self.tmp.name
        self.root = os.path.join(self.base, 'design')
        for d in ('record', 'sessions', 'research'):
            os.makedirs(os.path.join(self.root, d))
        self.write('sessions/2026-12-01.md', SESSION)
        self.write('research/06-willow.md', 'report\n')
        self.rec = record.Record(self.root)

    def tearDown(self):
        self.tmp.cleanup()

    def git(self, *args):
        subprocess.run(['git', '-C', self.base, *args], check=True, capture_output=True)

    def write(self, name, text):
        with open(os.path.join(self.root, name), 'w') as f:
            f.write(text)

    def read(self, name):
        with open(os.path.join(self.root, name)) as f:
            return f.read()

    def stage(self, name, text):
        self.write(name, text)
        self.git('add', os.path.join('design', name))

    def commit(self):
        if not os.path.isdir(os.path.join(self.base, '.git')):
            self.git('init', '-q', '-b', 'main')
            for k, v in (('user.name', 't'), ('user.email', 't@t'), ('commit.gpgsign', 'false')):
                self.git('config', k, v)
        self.git('add', '-A')
        self.git('commit', '-qm', 'x')

    def raw(self, log, entry):
        """Appends an entry by hand, past add's own checks, as an edit in an editor would."""
        with open(os.path.join(self.root, 'record', log + '.jsonl'), 'a') as f:
            f.write(json.dumps(entry) + '\n')

    def q(self, **kw):
        e = {'type': 'question', 'by': 'Lee', 'said': SAID, 'area': 'ipad', 'text': 't'}
        e.update(kw)
        return self.rec.add(e)

    def show(self, i):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            record.show(self.rec, self.rec.state(), i)
        return out.getvalue()

    def run_cmd(self, cmd, *args):
        """A command's output, run on this test's record."""
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            record.COMMANDS[cmd](self.rec, self.rec.state(), list(args))
        return out.getvalue()

    # adding

    def test_add_gives_ids_and_dates(self):
        a = self.rec.add(dec(), today='2026-12-01')
        b = self.rec.add(dec(), today='2026-12-02')
        self.assertEqual((a['id'], a['date']), ('D1', '2026-12-01'))
        self.assertEqual(b['id'], 'D2')
        self.assertEqual(self.q(code='B')['id'], 'B1')
        self.assertEqual(self.rec.add(exp())['id'], 'E1')
        self.assertEqual(self.rec.add(exp())['id'], 'E2')

    def test_add_needs_lee_or_claude_and_said(self):
        with self.assertRaisesRegex(record.Bad, 'by must be'):
            self.rec.add(dec(by='Dalia'))
        with self.assertRaisesRegex(record.Bad, 'said must'):
            self.rec.add(dec(said=''))

    def test_said_must_resolve(self):
        with self.assertRaisesRegex(record.Bad, 'no heading'):
            self.rec.add(dec(said='sessions/2026-12-01.md#nothing-here'))
        with self.assertRaisesRegex(record.Bad, 'does not exist'):
            self.rec.add(dec(said='sessions/2026-12-02.md#x'))

    def test_a_question_needs_one_of_the_two_codes(self):
        for code in ('L', 'A', 'P', None):
            with self.assertRaisesRegex(record.Bad, 'one of B, C'):
                self.q(**({'code': code} if code else {}))

    # decisions

    def test_replacing_a_replaced_decision_names_the_head(self):
        self.rec.add(dec())
        self.rec.add(dec(replaces=['D1']))
        with self.assertRaisesRegex(record.Bad, 'replace D2 instead'):
            self.rec.add(dec(replaces=['D1']))

    def test_updating_a_replaced_decision_is_refused_and_names_the_head(self):
        self.rec.add(dec())
        self.rec.add(dec(replaces=['D1']))
        with self.assertRaisesRegex(record.Bad, 'updates D1, which is no longer in force.*update D2 instead'):
            self.rec.add(dec(updates=['D1']))
        self.rec.add(dec(updates=['D2']))

    def test_answer_names_an_existing_decision(self):
        self.q(code='B')
        with self.assertRaisesRegex(record.Bad, 'does not exist'):
            self.rec.add({'type': 'answer', 'id': 'B1', 'by': 'Lee', 'said': SAID, 'decision': 'D9'})

    def test_claudes_own_calls_wait_for_agreement(self):
        self.rec.add(dec(by='Claude', title='own call'))
        self.rec.add(dec(by='Claude', title='proposed', agreed=['Lee']))
        self.rec.add(dec(by='Lee', title="Lee's"))
        self.assertEqual(self.rec.unagreed(self.rec.state()), ['D1'])
        self.rec.add({'type': 'agree', 'by': 'Lee', 'said': SAID, 'ids': ['D1']})
        self.assertEqual(self.rec.unagreed(self.rec.state()), [])

    def test_agreement_is_someone_elses(self):
        with self.assertRaises(record.Bad):
            self.rec.add(dec(by='Lee', agreed=['Lee']))
        self.rec.add(dec(by='Lee'))
        with self.assertRaises(record.Bad):
            self.rec.add({'type': 'agree', 'by': 'Lee', 'said': SAID, 'ids': ['D1']})
        with self.assertRaises(record.Bad):
            self.rec.add({'type': 'agree', 'by': 'Lee', 'said': SAID, 'ids': ['D9']})

    def test_claude_never_agrees_a_decision_of_lees(self):
        self.rec.add(dec(by='Lee'))
        with self.assertRaisesRegex(record.Bad, "only Lee agrees a decision; D1 is Lee's"):
            self.rec.add({'type': 'agree', 'by': 'Claude', 'said': SAID, 'ids': ['D1']})
        with self.assertRaisesRegex(record.Bad, "only Lee agrees a decision; D2 is Lee's"):
            self.rec.add(dec(by='Lee', agreed=['Claude']))
        self.rec.add(dec(by='Claude', agreed=['Lee']))

    def test_a_decision_relies_only_on_experiments_that_exist(self):
        with self.assertRaisesRegex(record.Bad, 'relies on E1, which does not exist'):
            self.rec.add(dec(relies_on=['E1']))
        self.rec.add(exp(status='done', results='heard at -28 dB'))
        self.rec.add(dec(relies_on=['E1']))
        self.assertIn('relied on by: D1', self.show('E1'))

    # who answers

    def test_who_answers_defaults_by_code(self):
        self.q(code='B')
        self.q(code='C')
        s = self.rec.state()
        self.assertEqual((s['for']['B1'], s['for']['C1']), ('Lee', 'Claude'))

    def test_who_answers_can_be_given_and_reassigned(self):
        self.q(code='B', **{'for': 'Claude'})
        self.assertEqual(self.rec.state()['for']['B1'], 'Claude')
        self.rec.add({'type': 'assign', 'by': 'Lee', 'said': SAID, 'ids': ['B1'], 'for': 'Lee'})
        self.assertEqual(self.rec.state()['for']['B1'], 'Lee')

    def test_who_answers_must_be_lee_or_claude(self):
        for party in ('counsel', 'Dalia'):
            with self.assertRaises(record.Bad):
                self.q(code='B', **{'for': party})
        self.q(code='B')
        with self.assertRaises(record.Bad):
            self.rec.add({'type': 'assign', 'by': 'Lee', 'said': SAID, 'ids': ['B1'], 'for': 'nobody'})

    # experiments

    def test_an_experiment_needs_its_question_method_and_status(self):
        for field in ('question', 'method', 'status'):
            with self.assertRaisesRegex(record.Bad, f'missing {field}'):
                self.rec.add({k: v for k, v in exp().items() if k != field})
        with self.assertRaisesRegex(record.Bad, 'status must be one of'):
            self.rec.add(exp(status='half-done'))

    def test_a_done_experiment_gives_results_and_a_dropped_one_says_why(self):
        with self.assertRaisesRegex(record.Bad, 'gives its results'):
            self.rec.add(exp(status='done'))
        with self.assertRaisesRegex(record.Bad, 'says why'):
            self.rec.add(exp(status='dropped'))
        self.rec.add(exp())
        with self.assertRaisesRegex(record.Bad, 'gives its results'):
            self.rec.add({'type': 'progress', 'id': 'E1', 'by': 'Claude', 'said': SAID, 'status': 'done'})

    def test_progress_moves_an_experiment_forward_only(self):
        self.rec.add(exp())
        self.rec.add({'type': 'progress', 'id': 'E1', 'by': 'Claude', 'said': SAID, 'status': 'running'})
        self.rec.add({'type': 'progress', 'id': 'E1', 'by': 'Claude', 'said': SAID, 'status': 'done',
                      'results': 'heard', 'evidence': ['~/Data/fumi/x.md']})
        s = self.rec.state()
        self.assertEqual(s['status']['E1'], 'done')
        self.assertEqual(self.rec.results(s, 'E1'), {'results': 'heard', 'evidence': ['~/Data/fumi/x.md']})
        for status in ('running', 'planned', 'dropped'):
            with self.assertRaisesRegex(record.Bad, 'E1 is done, so it cannot become'):
                self.rec.add({'type': 'progress', 'id': 'E1', 'by': 'Claude', 'said': SAID, 'status': status, 'why': 'w'})
        with self.assertRaisesRegex(record.Bad, 'not an experiment'):
            self.rec.add({'type': 'progress', 'id': 'E9', 'by': 'Claude', 'said': SAID, 'status': 'running'})

    def test_a_note_keeps_the_status_and_adds_evidence(self):
        self.rec.add(exp(status='done', results='heard', evidence=['~/Data/fumi/old/x.md']))
        self.rec.add({'type': 'progress', 'id': 'E1', 'by': 'Claude', 'said': SAID, 'why': 'the audio moved',
                      'evidence': ['~/Data/fumi/corpus/'], 'related': ['E1']})
        s = self.rec.state()
        self.assertEqual(s['status']['E1'], 'done')
        self.assertEqual(self.rec.results(s, 'E1'),
                         {'results': 'heard', 'evidence': ['~/Data/fumi/old/x.md', '~/Data/fumi/corpus/']})
        with self.assertRaisesRegex(record.Bad, 'without a status, says why'):
            self.rec.add({'type': 'progress', 'id': 'E1', 'by': 'Claude', 'said': SAID})
        with self.assertRaisesRegex(record.Bad, 'gives no results'):
            self.rec.add({'type': 'progress', 'id': 'E1', 'by': 'Claude', 'said': SAID, 'why': 'w', 'results': 'r'})
        self.rec.add(exp())
        self.rec.add({'type': 'progress', 'id': 'E2', 'by': 'Claude', 'said': SAID, 'why': 'seen elsewhere'})
        self.rec.add({'type': 'progress', 'id': 'E2', 'by': 'Claude', 'said': SAID, 'status': 'running'})
        self.assertEqual(self.rec.state()['status']['E2'], 'running')
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            record.show(self.rec, self.rec.state(), 'E1')
        self.assertIn('Claude: note', out.getvalue())

    def test_an_experiment_can_be_dropped_before_it_finishes(self):
        self.rec.add(exp())
        self.rec.add({'type': 'progress', 'id': 'E1', 'by': 'Lee', 'said': SAID, 'status': 'dropped', 'why': 'moot'})
        self.assertEqual(self.rec.state()['status']['E1'], 'dropped')

    def test_entries_go_to_their_own_logs(self):
        self.rec.add(dec())
        self.q(code='C')
        self.rec.add(exp())
        self.rec.add({'type': 'retag', 'by': 'Lee', 'ids': ['E1'], 'area': 'engine', 'why': 'w'})
        logs = {name: self.rec.read(name) for name in record.LOGS}
        self.assertEqual([e['type'] for e in logs['decisions']], ['decision'])
        self.assertEqual([e['type'] for e in logs['questions']], ['question'])
        self.assertEqual([e['type'] for e in logs['experiments']], ['experiment', 'retag'])
        self.assertEqual(self.rec.state()['area']['E1'], 'engine')
        with self.assertRaisesRegex(record.Bad, 'separate entries'):
            self.rec.add({'type': 'retag', 'by': 'Lee', 'ids': ['E1', 'D1'], 'area': 'engine', 'why': 'w'})

    # check

    def test_check_refuses_an_edited_or_removed_entry_in_any_log(self):
        self.rec.add(dec(text='first'))
        self.rec.add(dec(text='second'))
        self.rec.add(exp(method='first'))
        self.rec.add(exp(method='second'))
        self.q(code='B', text='first')
        self.q(code='B', text='second')
        self.commit()
        for rel in ('record/decisions.jsonl', 'record/experiments.jsonl', 'record/questions.jsonl'):
            before = self.read(rel)
            first, rest = before.split('\n', 1)
            for changed in (before.replace('first', 'changed'), rest):
                self.stage(rel, changed)
                errors = self.rec.check()
                self.assertTrue(any(rel in e and 'only ever added to' in e for e in errors), (rel, changed))
                self.assertFalse(any(record.REBASE in e for e in errors), errors)
            self.stage(rel, before)
        self.assertEqual(self.rec.check(), [])

    def test_check_reads_what_is_staged_not_the_working_tree(self):
        self.rec.add(dec(text='first'))
        self.commit()
        rel = 'record/decisions.jsonl'
        before = self.read(rel)
        self.stage(rel, before.replace('first', 'changed'))
        self.write(rel, before)
        self.assertTrue(any('only ever added to' in e for e in self.rec.check()))

    def test_an_unstaged_edit_does_not_block_another_commit(self):
        self.rec.add(dec(text='first'))
        self.commit()
        self.write('record/decisions.jsonl', self.read('record/decisions.jsonl').replace('first', 'changed'))
        self.stage('sessions/2026-12-01.md', SESSION + '\n## Later\n\nMore.\n')
        self.assertEqual(self.rec.check(), [])

    def test_a_commit_that_skipped_the_hook_is_caught_against_origin_main(self):
        self.rec.add(dec(text='first'))
        self.commit()
        self.git('update-ref', 'refs/remotes/origin/main', 'HEAD')
        self.write('record/decisions.jsonl', self.read('record/decisions.jsonl').replace('first', 'changed'))
        self.commit()
        self.assertEqual(self.rec.check(),
                         ['record/decisions.jsonl: text in origin/main was changed or removed; the record is only ever added to; '
                          + record.RECOVER])

    def test_a_bad_commit_is_recovered_by_putting_mains_text_back(self):
        self.rec.add(dec(text='first'))
        self.commit()
        self.git('update-ref', 'refs/remotes/origin/main', 'HEAD')
        good = self.read('record/decisions.jsonl')
        self.write('record/decisions.jsonl', good.replace('first', 'changed'))
        self.commit()
        self.stage('record/decisions.jsonl', good)
        self.assertEqual(self.rec.check(), [])
        self.rec.add(dec(text='next'))
        self.git('add', '-A')
        self.assertEqual(self.rec.check(), [])

    def test_a_commit_is_checked_by_its_own_tree(self):
        self.rec.add(dec(text='first'))
        self.commit()
        self.git('update-ref', 'refs/remotes/origin/main', 'HEAD')
        self.write('record/decisions.jsonl', self.read('record/decisions.jsonl').replace('first', 'changed'))
        self.write('product.md', '- A point (D9).\n')
        self.commit()
        self.git('checkout', '-q', 'HEAD~1', '--', '.')
        self.write('product.md', '')
        errors = record.Record(self.root).check(commit='HEAD')
        self.assertTrue(any('origin/main' in e for e in errors), errors)
        self.assertTrue(any('cites D9' in e for e in errors), errors)

    def test_check_allows_adding_to_a_session_at_its_end(self):
        self.commit()
        self.write('sessions/2026-12-01.md', SESSION + '\n## Later\n\nMore.\n')
        self.assertEqual(self.rec.check(), [])

    def test_check_refuses_rewriting_a_committed_session(self):
        self.commit()
        for changed in (SESSION.replace('Talk.', 'Other talk.'),
                        SESSION.replace('## The iPad key\n', '## The iPad key\n\nSlipped in.\n'),
                        SESSION[:-1]):
            self.stage('sessions/2026-12-01.md', changed)
            self.assertTrue(any('only ever added to' in e for e in self.rec.check()), changed)

    def test_check_refuses_removing_a_committed_session(self):
        self.commit()
        self.git('rm', '-q', 'design/sessions/2026-12-01.md')
        self.assertTrue(any('removed' in e for e in self.rec.check()))

    def test_uncommitted_session_text_can_change(self):
        self.commit()
        self.write('sessions/2026-12-02.md', '# 2 Dec\n\n## Gold\n\nDraft.\n')
        self.write('sessions/2026-12-02.md', '# 2 Dec\n\n## Gold\n\nRedrafted.\n')
        self.assertEqual(self.rec.check(), [])

    def test_check_refuses_a_heading_used_twice(self):
        self.write('sessions/2026-12-01.md', SESSION + '\n## The iPad key\n\nAgain.\n')
        self.assertTrue(any('used twice' in e for e in self.rec.check()))

    def test_check_refuses_citing_a_replaced_decision_in_any_design_page(self):
        self.rec.add(dec())
        self.rec.add(dec(replaces=['D1']))
        for page in ('product.md', 'plan.md', 'glossary.md', 'architecture.md'):
            self.write(page, '# p\n\n- A point (D1).\n- Another (D2, R6).\n')
            errors = self.rec.check()
            self.assertEqual(errors, [f'{page}:3: cites D1, replaced by D2'])
            os.remove(os.path.join(self.root, page))

    def test_check_refuses_citing_an_answered_question_or_missing_report(self):
        self.rec.add(dec())
        self.q(code='B')
        self.rec.add({'type': 'answer', 'id': 'B1', 'by': 'Lee', 'said': SAID, 'decision': 'D1'})
        self.write('plan.md', '- Open (B1). Research (R9).\n')
        errors = self.rec.check()
        self.assertTrue(any('cites B1, which is answered (D1)' in e for e in errors), errors)
        self.assertTrue(any('cites R9' in e for e in errors), errors)

    def test_check_refuses_citing_a_replaced_decision_in_a_flow_or_claude_md(self):
        self.rec.add(dec())
        self.rec.add(dec(replaces=['D1']))
        os.makedirs(os.path.join(self.root, 'flows'))
        self.write('flows/ipad.md', '1. Press the key (D2).\n2. It lands (D1).\n')
        with open(os.path.join(self.base, 'CLAUDE.md'), 'w') as f:
            f.write('# Map\n\nFor example `bin/record show D1`.\n')
        self.assertEqual(self.rec.check(), ['flows/ipad.md:2: cites D1, replaced by D2',
                                            '../CLAUDE.md:3: cites D1, replaced by D2'])

    def test_check_refuses_a_said_that_is_missing_or_does_not_resolve(self):
        cases = {
            '': 'said must be',
            'sessions/2026-12-01.md': 'said must be',
            'history-v1.md#the-ipad-key': 'said must be',
            'sessions/1-Dec.md#the-ipad-key': 'said must be',
            'sessions/2026-12-02.md#the-ipad-key': 'does not exist',
            'sessions/2026-12-01.md#nothing-here': 'no heading',
        }
        for said, error in cases.items():
            self.write('record/decisions.jsonl', '')
            e = dec(id='D1', date='2026-12-01', said=said)
            if not said:
                del e['said']
            self.raw('decisions', e)
            errors = self.rec.check()
            self.assertTrue(len(errors) == 1 and error in errors[0], (said, errors))
        self.write('record/decisions.jsonl', '')
        self.raw('decisions', dec(id='D1', date='2026-12-01'))
        self.raw('decisions', {'type': 'retag', 'date': '2026-12-01', 'by': 'Lee', 'ids': ['D1'], 'area': 'x', 'why': 'w'})
        self.assertEqual(self.rec.check(), [])

    def test_add_refuses_a_said_without_its_section(self):
        with self.assertRaisesRegex(record.Bad, 'said must be'):
            self.rec.add(dec(said='sessions/2026-12-01.md'))

    def test_related_ids_must_exist(self):
        self.rec.add(dec())
        self.rec.add(exp())
        self.q(code='B', related=['D1', 'E1', 'R6'])
        self.q(code='C', related=['B1'])
        for bad in ('D9', 'E9', 'B9', 'R9', 'X1'):
            with self.assertRaisesRegex(record.Bad, f'related {bad}, which does not exist'):
                self.q(code='B', related=[bad])
        self.raw('questions', {'type': 'question', 'id': 'B3', 'date': '2026-12-01', 'by': 'Lee', 'said': SAID,
                               'area': 'ipad', 'text': 't', 'related': ['D7']})
        self.assertEqual(self.rec.check(), ['record/questions.jsonl:3: related D7, which does not exist'])

    # staged

    def staged_cases(self):
        """Each bad change, as (file, text), on top of a committed record with D1 replaced by D2 and E1."""
        bad = dict(SAID=dec(id='D3', date='2026-12-01', said='sessions/2026-12-01.md#nowhere'),
                   RELATED={'type': 'question', 'id': 'B1', 'date': '2026-12-01', 'by': 'Lee', 'said': SAID,
                            'area': 'ipad', 'text': 't', 'related': ['D9']})
        decisions = self.read('record/decisions.jsonl')
        return {
            'said': ('record/decisions.jsonl', decisions + json.dumps(bad['SAID']) + '\n'),
            'related': ('record/questions.jsonl', json.dumps(bad['RELATED']) + '\n'),
            'heading': ('sessions/2026-12-01.md', SESSION + '\n## The iPad key\n\nAgain.\n'),
            'citation': ('product.md', '- A point (D1).\n'),
        }

    def committed_record(self):
        self.rec.add(dec())
        self.rec.add(dec(replaces=['D1']))
        self.rec.add(exp())
        self.write('record/questions.jsonl', '')
        self.write('product.md', '- A point (D2).\n')
        self.commit()

    def test_staged_check_refuses_what_is_staged_even_with_a_clean_working_tree(self):
        self.committed_record()
        for kind, (rel, text) in self.staged_cases().items():
            before = self.read(rel)
            self.stage(rel, text)
            self.write(rel, before)
            self.assertEqual(self.rec.check(), [], kind)
            self.assertNotEqual(self.rec.check(staged=True), [], kind)
            self.stage(rel, before)

    def test_staged_check_passes_a_good_commit_over_a_dirty_working_tree(self):
        self.committed_record()
        self.stage('sessions/2026-12-01.md', SESSION + '\n## Later\n\nMore.\n')
        for kind, (rel, text) in self.staged_cases().items():
            self.write(rel, text)
            self.assertNotEqual(self.rec.check(), [], kind)
            self.assertEqual(self.rec.check(staged=True), [], kind)

    def test_staged_check_refuses_a_said_in_an_untracked_session(self):
        self.committed_record()
        self.write('sessions/2026-12-02.md', '# 2 Dec\n\n## Gold\n\nDraft.\n')
        self.raw('decisions', dec(id='D3', date='2026-12-02', said='sessions/2026-12-02.md#gold'))
        self.git('add', 'design/record/decisions.jsonl')
        self.assertEqual(self.rec.check(), [])
        self.assertTrue(any('does not exist' in e for e in self.rec.check(staged=True)))

    # merging and rebasing

    def diverge(self):
        """main and a feature branch each add an entry after a shared one; origin/main points at main."""
        self.rec.add(dec(title='shared'))
        self.commit()
        self.git('checkout', '-q', '-b', 'feature')
        self.rec.add(dec(title='feature'))
        self.commit()
        feature = self.read('record/decisions.jsonl')
        self.git('checkout', '-q', 'main')
        self.rec.add(dec(title='main'))
        self.commit()
        main = self.read('record/decisions.jsonl')
        self.git('update-ref', 'refs/remotes/origin/main', 'main')
        self.git('checkout', '-q', 'feature')
        return main, feature

    def test_a_branch_behind_origin_main_passes(self):
        self.diverge()
        self.assertEqual(self.rec.check(), [])

    def test_a_branch_with_no_origin_passes(self):
        self.rec.add(dec())
        self.commit()
        self.rec.add(dec())
        self.git('add', '-A')
        self.assertEqual(self.rec.check(), [])

    def test_a_rebase_with_mains_text_first_passes(self):
        main, feature = self.diverge()
        self.git('reset', '-q', '--hard', 'main')
        # The branch's own entries are added again after main's, so they take the next ids.
        self.write('record/decisions.jsonl', main + feature.splitlines(keepends=True)[1].replace('"D2"', '"D3"'))
        self.commit()
        self.assertEqual(self.rec.check(), [])

    def test_a_main_first_merge_is_refused_against_head(self):
        main, feature = self.diverge()
        self.git('merge', '-q', '-s', 'ours', '--no-commit', 'main')
        self.stage('record/decisions.jsonl', main + feature.splitlines(keepends=True)[1])
        errors = [e for e in self.rec.check() if 'only ever added to' in e]
        self.assertTrue(any('in HEAD' in e and record.REBASE in e for e in errors), errors)

    def test_a_behind_branch_that_rewrites_merge_base_text_is_refused(self):
        self.diverge()
        self.write('record/decisions.jsonl', self.read('record/decisions.jsonl').replace('shared', 'changed'))
        self.commit()
        errors = self.rec.check()
        self.assertTrue(any('origin/main' in e and record.RECOVER in e for e in errors), errors)

    def test_a_branch_first_merge_is_told_to_rebase(self):
        main, feature = self.diverge()
        self.git('merge', '-q', '-s', 'ours', '--no-commit', 'main')
        self.stage('record/decisions.jsonl', feature + main.splitlines(keepends=True)[1])
        for when in ('merging', 'merged'):
            if when == 'merged':
                self.git('commit', '-qm', 'merge')
            errors = [e for e in self.rec.check() if 'only ever added to' in e]
            self.assertTrue(errors and all(record.REBASE in e for e in errors), (when, errors))

    # attribution

    def test_an_unagreed_claude_call_is_marked_where_it_is_cited(self):
        self.rec.add(dec(by='Claude', title='own call'))
        self.rec.add(dec(by='Claude', title='agreed', agreed=['Lee']))
        self.rec.add(dec(by='Lee', title="Lee's"))
        self.write('product.md', "- A (D1 (Claude's call), D2, D3).\n")
        with open(os.path.join(self.base, 'CLAUDE.md'), 'w') as f:
            f.write("- Proposed (D1 (Claude's call)).\n")
        self.assertEqual(self.rec.check(), [])
        self.write('product.md', "- A (D1).\n- B (D2 (Claude's call)).\n- C (D3 (Claude's call)).\n")
        self.assertEqual(self.rec.check(), [
            'product.md:1: cites D1, Claude\'s own call not yet agreed, without "(Claude\'s call)" after it',
            "product.md:2: marks D2 as Claude's call, but it is Lee's or agreed",
            "product.md:3: marks D3 as Claude's call, but it is Lee's or agreed"])
        self.rec.add({'type': 'agree', 'by': 'Lee', 'said': SAID, 'ids': ['D1']})
        self.write('product.md', "- A (D1).\n")
        self.assertEqual(self.rec.check(), ["../CLAUDE.md:1: marks D1 as Claude's call, but it is Lee's or agreed"])

    def test_a_marker_follows_the_id_or_a_code_span_of_the_id_alone(self):
        self.rec.add(dec(by='Claude', title='own call'))
        self.write('product.md', "- `D1` (Claude's call).\n- `D1 (Claude's call)`.\n- (D1 (Claude\u2019s call)).\n")
        self.assertEqual(self.rec.check(), [])
        for line in ("- `bin/record show D1`, then (Claude's call).\n", "- `bin/record show D1` (Claude's call).\n",
                     "- `D1 anything` (Claude's call).\n"):
            self.write('product.md', line)
            self.assertEqual(len(self.rec.check()), 1, line)

    def test_an_id_range_is_refused(self):
        for _ in range(3):
            self.rec.add(dec())
        for text in ('D1 to D3', 'D1\u2013D3', 'D1-D3', 'E1 to E2', 'D1 through D3', 'D1\u2026D3', 'D1...D3',
                     'D1\u20133', 'D1-3', 'D149\u2013151', 'E1\u20142', 'B1\u20263'):
            self.write('product.md', f'- Points ({text}).\n')
            self.assertTrue(any('names the range' in e for e in self.rec.check()), text)
        for prose in ('E1 to 10 GB', 'E1 to 200 dictations', 'D1 to E1'):
            self.write('product.md', f'- About {prose}.\n')
            self.assertFalse(any('names the range' in e for e in self.rec.check()), prose)

    def test_check_refuses_unknown_arguments(self):
        for args in (['check', '--stagd'], ['check', '--staged', '--commit', 'HEAD'], ['check', '--commit']):
            with contextlib.redirect_stderr(io.StringIO()) as err:
                self.assertEqual(record.main(args), 1, args)
            self.assertIn('check takes' if args[-1] != '--commit' else 'takes a revision', err.getvalue())

    def test_a_conflict_is_reported_alone_except_when_judging_a_commit(self):
        self.diverge()
        subprocess.run(['git', '-C', self.base, 'merge', '-q', 'main'], capture_output=True)
        conflict = ['the index has unmerged entries, a conflict: resolve it, then check again']
        for kw in ({}, {'staged': True}):
            self.assertEqual(self.rec.check(**kw), conflict, kw)
        self.assertEqual(self.rec.check(commit='HEAD'), [])

    # replay

    def test_replay_refuses_someone_outside_lee_and_claude(self):
        self.raw('decisions', {**dec(by='Natasha'), 'id': 'D1', 'date': '2026-12-01'})
        self.assertTrue(any('by must be' in e for e in self.rec.check()))

    def test_unknown_fields_are_refused(self):
        for field in ('update', 'buildson', 'builds_on', 'experiments'):
            with self.assertRaisesRegex(record.Bad, f'unknown field {field}'):
                self.rec.add(dec(**{field: ['D1']}))
        with self.assertRaisesRegex(record.Bad, 'unknown field colour'):
            self.q(code='B', colour='red')

    def test_lees_own_decision_may_rely_on_another(self):
        self.rec.add(dec())
        self.rec.add(dec(relies_on=['D1']))
        self.assertEqual(self.rec.state()['relied_on_by'], {'D1': ['D2']})

    def test_a_question_for_lee_is_closed_only_by_lee_or_by_his_or_an_agreed_decision(self):
        self.rec.add(dec(by='Claude', title='own call'))
        self.rec.add(dec(by='Claude', title='agreed', agreed=['Lee']))
        self.rec.add(dec(title="Lee's"))
        for n in range(4):
            self.q(code='B')
        answer = {'type': 'answer', 'by': 'Claude', 'said': SAID}
        for by in ('Claude', 'Lee'):
            with self.assertRaisesRegex(record.Bad, "B1 is Lee's to answer, and D1 is Claude's own call"):
                self.rec.add({**answer, 'by': by, 'id': 'B1', 'decision': 'D1'})
        with self.assertRaisesRegex(record.Bad, "B1 is Lee's to answer"):
            self.rec.add({**answer, 'id': 'B1', 'dropped': 'moot'})
        self.rec.add({**answer, 'id': 'B2', 'decision': 'D2'})
        self.rec.add({**answer, 'id': 'B3', 'decision': 'D3'})
        self.rec.add({**answer, 'by': 'Lee', 'id': 'B4', 'dropped': 'moot'})
        self.q(code='C')
        self.rec.add({**answer, 'id': 'C1', 'dropped': 'answered elsewhere'})

    # relying on

    def test_an_unagreed_claude_call_cannot_update_or_replace(self):
        self.rec.add(dec())
        for field in ('updates', 'replaces'):
            with self.assertRaisesRegex(record.Bad, 'give the ids it reads as relies_on'):
                self.rec.add(dec(by='Claude', **{field: ['D1']}))
        self.rec.add(dec(by='Claude', agreed=['Lee'], updates=['D1']))

    def test_relying_takes_nothing_out_of_force_and_marks_claudes_own_calls(self):
        self.rec.add(dec(title='Lee'))
        self.rec.add(dec(by='Claude', title='reading', relies_on=['D1']))
        self.rec.add(dec(by='Claude', title='agreed', agreed=['Lee'], relies_on=['D1']))
        self.rec.add(dec(title="Lee's", relies_on=['D1']))
        s = self.rec.state()
        self.assertTrue(self.rec.current(s, 'D1'))
        self.assertNotIn('D1', s['updated_by'])
        out = self.show('D1')
        self.assertIn("relied on by: D2 (Claude's call), D3, D4", out)
        self.assertNotIn('updated by', out)
        with self.assertRaisesRegex(record.Bad, 'relies on D9, which does not exist'):
            self.rec.add(dec(by='Claude', relies_on=['D9']))

    def test_relies_on_is_judged_after_the_replay_across_logs_both_ways(self):
        # Findings replay before decisions and questions after them, so each reference here points forward in the replay.
        self.raw('findings', finding(id='F1', date='2026-12-01', relies_on=['D1', 'B1']))
        self.raw('decisions', dec(id='D1', date='2026-12-01', relies_on=['F1', 'B1', 'E1']))
        self.raw('experiments', exp(id='E1', date='2026-12-01', relies_on=['D1', 'F1', 'C1']))
        self.raw('questions', {'type': 'question', 'id': 'B1', 'date': '2026-12-01', 'by': 'Lee', 'said': SAID,
                               'area': 'ipad', 'text': 't', 'relies_on': ['D1', 'F1', 'E1'], 'part_of': 'C1'})
        self.raw('questions', {'type': 'question', 'id': 'C1', 'date': '2026-12-01', 'by': 'Lee', 'said': SAID,
                               'area': 'ipad', 'text': 't'})
        self.assertEqual(self.rec.check(), [])
        self.assertEqual(self.rec.state()['relied_on_by']['D1'], ['E1', 'F1', 'B1'])
        self.raw('findings', finding(id='F2', date='2026-12-01', relies_on=['D9', 'R6']))
        self.raw('decisions', dec(id='D2', date='2026-12-01', relies_on=['F9']))
        self.raw('questions', {'type': 'question', 'id': 'B2', 'date': '2026-12-01', 'by': 'Lee', 'said': SAID,
                               'area': 'ipad', 'text': 't', 'part_of': 'D1'})
        self.raw('questions', {'type': 'question', 'id': 'B3', 'date': '2026-12-01', 'by': 'Lee', 'said': SAID,
                               'area': 'ipad', 'text': 't', 'part_of': 'B9'})
        self.assertEqual(sorted(self.rec.check()), sorted([
            'record/findings.jsonl:2: relies on D9, which does not exist',
            'record/findings.jsonl:2: relies on R6, which does not exist',
            'record/decisions.jsonl:2: relies on F9, which does not exist',
            'record/questions.jsonl:3: part of D1, which does not exist',
            'record/questions.jsonl:4: part of B9, which does not exist']))

    def test_relies_on_is_refused_where_it_has_no_place(self):
        self.rec.add(dec())
        self.q(code='B')
        self.rec.add(exp())
        cases = [{'type': 'agree', 'ids': ['D1']}, {'type': 'note', 'id': 'B1', 'text': 't'},
                 {'type': 'answer', 'id': 'B1', 'decision': 'D1'}, {'type': 'assign', 'ids': ['B1'], 'for': 'Lee'},
                 {'type': 'progress', 'id': 'E1', 'status': 'running'},
                 {'type': 'retag', 'ids': ['D1'], 'area': 'x', 'why': 'w'}]
        for e in cases:
            with self.assertRaisesRegex(record.Bad, 'unknown field relies_on'):
                self.rec.add({'by': 'Lee', 'said': SAID, **e, 'relies_on': ['D1']})

    # what's affected

    def test_affected_names_what_relies_on_a_replaced_decision_or_finding(self):
        self.rec.add(dec(title='old'))                            # D1
        self.rec.add(dec(title='new', replaces=['D1']))           # D2
        self.rec.add(dec(title='resting', relies_on=['D1', 'D2']))  # D3, affected
        self.rec.add(dec(title='gone', relies_on=['D1']))         # D4, replaced below, so not affected
        self.rec.add(dec(replaces=['D4']))                        # D5
        self.rec.add(finding(text='old finding'))                 # F1
        self.rec.add(finding(text='new finding', replaces=['F1']))  # F2
        self.rec.add(finding(text='resting finding', relies_on=['F1']))  # F3, affected
        self.q(code='B', text='open', relies_on=['F1', 'D1'])     # B1, affected
        self.q(code='B', text='answered', relies_on=['D1'])       # B2, answered below, so not affected
        self.rec.add({'type': 'answer', 'id': 'B2', 'by': 'Lee', 'said': SAID, 'decision': 'D2'})
        self.rec.add(exp(relies_on=['D1']))                       # experiments are not counted
        s = self.rec.state()
        self.assertEqual(self.rec.affected(s), [('D3', ['D1']), ('F3', ['F1']), ('B1', ['F1', 'D1'])])
        self.assertEqual(self.run_cmd('affected'), 'D3  resting\n      relies on D1, replaced by D2\n'
                         'F3  resting finding\n      relies on F1, replaced by F2\n'
                         'B1  open\n      relies on F1, replaced by F2; D1, replaced by D2\n')
        self.assertIn('relying on a decision or finding since replaced: 3', self.run_cmd('overview'))

    def test_other_commands_refuse_unknown_arguments(self):
        for args in (['overview', '--x'], ['unagreed', 'ipad', 'more'], ['show', 'D1', 'D2'], ['area', '--all'],
                     ['questions', 'ipad', 'more'], ['experiments', '--stats', 'done'], ['findings', 'a', 'b'],
                     ['affected', 'ipad'], ['show'], ['area']):
            with contextlib.redirect_stderr(io.StringIO()) as err:
                self.assertEqual(record.main(args), 1, args)
            self.assertTrue(err.getvalue(), args)

    def test_headings_in_fenced_code_are_not_sections(self):
        self.write('sessions/2026-12-01.md', SESSION + '\n```\n## The iPad key\n# comment\n```\n')
        self.assertEqual(self.rec.check(), [])
        with self.assertRaisesRegex(record.Bad, 'no heading'):
            self.rec.add(dec(said='sessions/2026-12-01.md#comment'))

    def test_model_sizes_are_not_citations(self):
        self.write('product.md', '- A 0.8B, a 2B and a 27B model.\n')
        self.assertEqual(self.rec.check(), [])

    def test_check_refuses_citing_an_experiment_that_does_not_exist(self):
        self.rec.add(exp(status='done', results='r'))
        self.write('product.md', '- Measured (E1); planned (E2).\n')
        self.assertEqual(self.rec.check(), ['product.md:1: cites E2, which does not exist'])

    def test_check_refuses_a_source_without_a_report(self):
        self.rec.add(dec(sources=['R6']))
        self.rec.add(dec(sources=['R7']))
        self.assertEqual(self.rec.check(), ['record/decisions.jsonl:2: cites R7, which has no report in research/'])

    def test_progress_carries_sources_and_related_and_check_reads_them(self):
        self.rec.add(dec(sources=['R6']))
        self.rec.add(exp())
        progress = {'type': 'progress', 'id': 'E1', 'by': 'Claude', 'said': SAID, 'status': 'running'}
        with self.assertRaisesRegex(record.Bad, 'related D9, which does not exist'):
            self.rec.add({**progress, 'related': ['D1', 'D9']})
        self.rec.add({**progress, 'sources': ['R6'], 'related': ['D1']})
        self.assertEqual(self.rec.check(), [])
        self.raw('experiments', {**progress, 'status': 'done', 'results': 'r', 'sources': ['R7'], 'date': '2026-12-01'})
        self.assertEqual(self.rec.check(), ['record/experiments.jsonl:3: cites R7, which has no report in research/'])

    def test_check_refuses_missing_evidence_in_the_repository_only(self):
        self.rec.add(exp(status='done', results='r', evidence=['~/Data/fumi/benchmark/results.md', 'research/06-willow.md',
                                                               'https://apps.apple.com/gb/app/id1']))
        self.rec.add(exp(status='done', results='r', evidence=['research/99-nothing.md']))
        self.assertEqual(self.rec.check(), ['record/experiments.jsonl:2: evidence research/99-nothing.md does not exist'])

    def test_evidence_outside_the_design_folder_is_judged_as_staged_or_committed(self):
        os.makedirs(os.path.join(self.base, 'pipeline', 'experiments', 'E1'))
        data = os.path.join(self.base, 'pipeline', 'experiments', 'E1', 'data.json')
        with open(data, 'w') as f:
            f.write('{}\n')
        self.commit()
        self.rec.add(exp(status='done', results='r', evidence=['../pipeline/experiments/E1/data.json',
                                                               '../pipeline/experiments/E1/']))
        self.rec.add(exp(status='done', results='r', evidence=['../pipeline/experiments/E2/data.json']))
        missing = ['record/experiments.jsonl:2: evidence ../pipeline/experiments/E2/data.json does not exist']
        self.git('add', 'design')
        self.assertEqual(self.rec.check(), missing)
        self.assertEqual(self.rec.check(staged=True), missing)
        self.git('rm', '-q', '--cached', 'pipeline/experiments/E1/data.json')
        self.assertEqual(self.rec.check(), missing)
        self.assertEqual(sorted(self.rec.check(staged=True)), sorted(missing + [
            'record/experiments.jsonl:1: evidence ../pipeline/experiments/E1/data.json does not exist',
            'record/experiments.jsonl:1: evidence ../pipeline/experiments/E1/ does not exist']))
        self.git('add', 'pipeline')
        self.git('commit', '-qm', 'y')
        self.assertEqual(self.rec.check(commit='HEAD'), missing)

    def test_area_view_and_retag(self):
        self.rec.add(dec())
        self.rec.add(dec(replaces=['D1']))
        self.rec.add(dec(area='engine'))
        self.rec.add(exp(area='engine'))
        self.rec.add(finding(area='engine'))
        self.rec.add(finding(area='engine', replaces=['F1']))
        self.rec.add({'type': 'retag', 'by': 'Lee', 'ids': ['D3'], 'area': 'ipad', 'why': 'belongs with the key'})
        rows = {a: (d, f, q, x) for a, d, f, q, x in self.rec.areas(self.rec.state())}
        self.assertEqual(rows['ipad'][0], ['D2', 'D3'])
        self.assertEqual(rows['engine'], ([], ['F2'], [], ['E1']))
        self.assertIn('engine                 0 in force    1 findings    0 open    1 experiments', self.run_cmd('overview'))
        self.assertIn('\nFindings:\nF2  ', self.run_cmd('area', 'engine'))

    # findings

    def test_add_gives_finding_ids_and_needs_area_and_text(self):
        self.assertEqual(self.rec.add(finding())['id'], 'F1')
        self.assertEqual(self.rec.add(finding(how='read the code', known='since 1.2', command='ls', result='three',
                                              evidence=['research/06-willow.md'], sources=['R6'], related=['F1'],
                                              cites=[SAID], product_wide=True, ledger={'id': 'f-12'}))['id'], 'F2')
        for field in ('area', 'text'):
            with self.assertRaisesRegex(record.Bad, f'missing {field}'):
                self.rec.add({k: v for k, v in finding().items() if k != field})
        with self.assertRaisesRegex(record.Bad, 'unknown field title on a finding'):
            self.rec.add(finding(title='t'))
        self.assertEqual(self.rec.read('findings')[0]['type'], 'finding')

    def test_a_finding_replaces_only_findings_in_force(self):
        self.rec.add(dec())
        self.rec.add(finding())
        with self.assertRaisesRegex(record.Bad, 'replaces D1, which is not a finding'):
            self.rec.add(finding(replaces=['D1']))
        with self.assertRaisesRegex(record.Bad, 'replaces F9, which is not a finding'):
            self.rec.add(finding(replaces=['F9']))
        with self.assertRaisesRegex(record.Bad, 'replaces F1, which is not a decision'):
            self.rec.add(dec(replaces=['F1']))
        self.rec.add(finding(replaces=['F1']))
        with self.assertRaisesRegex(record.Bad, 'F1 was already replaced by F2; replace F2 instead'):
            self.rec.add(finding(replaces=['F1']))
        s = self.rec.state()
        self.assertFalse(self.rec.current(s, 'F1'))
        self.assertTrue(self.rec.current(s, 'F2'))

    def test_findings_lists_those_in_force(self):
        self.rec.add(finding(text='old'))
        self.rec.add(finding(text='new', replaces=['F1']))
        self.rec.add(finding(text='elsewhere', area='engine'))
        self.assertEqual(self.run_cmd('findings'), '{0}  {1}  new\n{2}  {1}  elsewhere\n'.format(
            'F2', self.rec.state()['find']['F2']['date'], 'F3'))
        self.assertEqual(self.run_cmd('findings', 'engine').split('  ')[0], 'F3')

    def test_show_gives_a_finding_its_replacement_and_what_relies_on_it(self):
        self.rec.add(finding())
        self.rec.add(dec(by='Claude', relies_on=['F1']))
        self.rec.add(dec(relies_on=['F1']))
        out = self.show('F1')
        self.assertIn('in force', out)
        self.assertIn("relied on by: D1 (Claude's call), D2", out)
        self.rec.add(finding(replaces=['F1']))
        self.rec.add(finding(replaces=['F2']))
        self.assertIn('replaced by F3', self.show('F1'))

    def test_retag_moves_a_finding(self):
        self.rec.add(finding())
        self.rec.add({'type': 'retag', 'by': 'Lee', 'ids': ['F1'], 'area': 'engine', 'why': 'w'})
        self.assertEqual([e['type'] for e in self.rec.read('findings')], ['finding', 'retag'])
        self.assertEqual(self.rec.state()['area']['F1'], 'engine')
        self.assertIn('now under: engine', self.show('F1'))
        with self.assertRaisesRegex(record.Bad, 'separate entries'):
            self.rec.add({'type': 'retag', 'by': 'Lee', 'ids': ['F1', 'D1'], 'area': 'engine', 'why': 'w'})

    def test_check_refuses_citing_a_missing_or_replaced_finding(self):
        self.rec.add(finding())
        self.rec.add(finding(replaces=['F1']))
        self.write('product.md', '- Seen (F2).\n- Once (F1).\n- Never (F9).\n')
        self.assertEqual(self.rec.check(), ['product.md:2: cites F1, replaced by F2',
                                            'product.md:3: cites F9, which does not exist'])

    def test_a_finding_range_is_refused(self):
        for _ in range(3):
            self.rec.add(finding())
        for text in ('F1 to F3', 'F1\u2013F3', 'F1-3'):
            self.write('product.md', f'- Seen ({text}).\n')
            self.assertTrue(any('names the range' in e for e in self.rec.check()), text)

    # answers

    def test_an_answer_names_exactly_one_of_decision_decisions_or_dropped(self):
        self.rec.add(dec())
        self.rec.add(dec())
        self.q(code='B')
        answer = {'type': 'answer', 'id': 'B1', 'by': 'Lee', 'said': SAID}
        for bad in ({}, {'decision': 'D1', 'decisions': ['D2']}, {'decision': 'D1', 'dropped': 'moot'},
                    {'decisions': ['D1'], 'dropped': 'moot'}, {'decisions': []}):
            with self.assertRaisesRegex(record.Bad, 'exactly one'):
                self.rec.add({**answer, **bad})
        with self.assertRaisesRegex(record.Bad, 'decisions is a list of strings'):
            self.rec.add({**answer, 'decisions': 'D1'})
        with self.assertRaisesRegex(record.Bad, 'answered by D9, which does not exist'):
            self.rec.add({**answer, 'decisions': ['D1', 'D9']})
        self.rec.add({**answer, 'decisions': ['D1', 'D2']})
        self.assertIn(': D1, D2', self.show('B1'))
        self.write('plan.md', '- Open (B1).\n')
        self.assertEqual(self.rec.check(), ['plan.md:1: cites B1, which is answered (D1, D2)'])

    def test_each_decision_answering_a_question_for_lee_is_his_or_agreed(self):
        self.rec.add(dec(title="Lee's"))
        self.rec.add(dec(by='Claude', title='own call'))
        self.q(code='B')
        with self.assertRaisesRegex(record.Bad, "B1 is Lee's to answer, and D2 is Claude's own call"):
            self.rec.add({'type': 'answer', 'id': 'B1', 'by': 'Lee', 'said': SAID, 'decisions': ['D1', 'D2']})
        self.rec.add({'type': 'agree', 'by': 'Lee', 'said': SAID, 'ids': ['D2']})
        self.rec.add({'type': 'answer', 'id': 'B1', 'by': 'Lee', 'said': SAID, 'decisions': ['D1', 'D2']})

    def test_an_answer_from_ledger_may_name_claudes_own_calls(self):
        self.rec.add(dec(by='Claude', title='own call'))
        self.q(code='B')
        self.q(code='B')
        self.rec.add({'type': 'answer', 'id': 'B1', 'by': 'Claude', 'said': SAID, 'decision': 'D1', 'ledger': True})
        self.rec.add({'type': 'answer', 'id': 'B2', 'by': 'Claude', 'said': SAID, 'decisions': ['D1'], 'ledger': True})
        self.q(code='B')
        for bad in (False, {'id': 'x'}, 'true'):
            with self.assertRaisesRegex(record.Bad, 'ledger on an answer is true'):
                self.rec.add({'type': 'answer', 'id': 'B3', 'by': 'Lee', 'said': SAID, 'decision': 'D1', 'ledger': bad})

    # ledger

    def test_the_ledger_field_takes_its_shape_by_entry_type(self):
        for given in record.GIVEN:
            self.rec.add(dec(ledger={'id': 'd-1', 'given': given}))
        for bad in ({'id': 'd-1'}, {'id': 'd-1', 'given': 'mine'}, {'id': 'd-1', 'given': ['own']},
                    {'id': 1, 'given': 'own'}, {'id': '', 'given': 'own'}, {'id': 'd-1', 'given': 'own', 'x': 1},
                    'd-1', True):
            with self.assertRaisesRegex(record.Bad, 'ledger on a decision is .*one of own, carried, your-call, dont-care'):
                self.rec.add(dec(ledger=bad))
        self.q(code='B', ledger={'id': 'q-1'})
        self.rec.add(finding(ledger={'id': 'f-1'}))
        for make, noun in ((lambda **kw: self.q(code='B', **kw), 'question'), (lambda **kw: self.rec.add(finding(**kw)), 'finding')):
            for bad in ({'id': 'x', 'given': 'own'}, {}, {'id': 2}, True):
                with self.assertRaisesRegex(record.Bad, f'ledger on a {noun} is'):
                    make(ledger=bad)
        with self.assertRaisesRegex(record.Bad, 'unknown field ledger on a experiment'):
            self.rec.add(exp(ledger={'id': 'e-1'}))

    def test_show_says_how_a_decision_came_from_ledger(self):
        words = {'own': None, 'carried': 'carried over from the documents before Ledger: whose it was is unknown',
                 'your-call': 'Lee said: your call', 'dont-care': "Lee said: don't care"}
        for n, (given, said) in enumerate(words.items(), 1):
            self.rec.add(dec(by='Claude', ledger={'id': f'd-{n}', 'given': given}))
            out = self.show(f'D{n}')
            for other in words.values():
                if other:
                    (self.assertIn if other == said else self.assertNotIn)(other, out)

    def test_unagreed_takes_an_area_and_marks_carried_calls(self):
        self.rec.add(dec(by='Claude', title='own'))
        self.rec.add(dec(by='Claude', title='carried', area='engine', ledger={'id': 'd-2', 'given': 'carried'}))
        self.rec.add(dec(by='Claude', title='agreed', area='engine', agreed=['Lee']))
        date = self.rec.state()['dec']['D1']['date']
        self.assertEqual(self.run_cmd('unagreed'), f'D1  {date}  own\nD2  {date}  carried  (carried)\n')
        self.assertEqual(self.run_cmd('unagreed', 'engine'), f'D2  {date}  carried  (carried)\n')

    # decisions' and questions' fields

    def test_a_decision_carries_its_reasons_and_their_shapes_are_checked(self):
        self.rec.add(dec(why='because', rules_out=['a'], alternatives=['b'], grounds=['c'], cites=[SAID],
                         evidence=['research/06-willow.md'], product_wide=False))
        for field, value, shape in (('why', ['w'], 'a string'), ('rules_out', 'a', 'a list of strings'),
                                    ('alternatives', [1], 'a list of strings'), ('grounds', 'c', 'a list of strings'),
                                    ('product_wide', 'yes', 'true or false'), ('relies_on', 'D1', 'a list of strings'),
                                    ('cites', SAID, 'a list of strings')):
            with self.assertRaisesRegex(record.Bad, f'{field} is {shape}'):
                self.rec.add(dec(**{field: value}))
        self.rec.add(dec(evidence=['research/99-nothing.md']))
        self.assertEqual(self.rec.check(), ['record/decisions.jsonl:2: evidence research/99-nothing.md does not exist'])

    def test_a_question_carries_relies_on_part_of_cites_and_ledger(self):
        self.rec.add(dec())
        self.q(code='B')
        self.q(code='C', relies_on=['D1'], part_of='B1', cites=[SAID], ledger={'id': 'q-2'})
        with self.assertRaisesRegex(record.Bad, 'part of B9, which does not exist'):
            self.q(code='C', part_of='B9')

    # history

    HISTORY = (
        '# Space homing\n'
        '\n'
        '## Placement route\n'
        '\n'
        '### Decision\n'
        '\n'
        'First.\n'
        '\n'
        '## Other route\n'
        '\n'
        '### Decision\n'
        '\n'
        '   ### Indented note\n'
        '\n'
        '#### 2026-10-25 — revised\n'
        '\n'
        '````\n'
        '```md\n'
        '## Fenced inner\n'
        '```\n'
        '````\n'
        '\n'
        '#### 2026-10-25 — revised\n'
        '\n'
        '    ## Indented four is code\n'
        '#hashtag\n'
    )

    def history(self, text=None):
        os.makedirs(os.path.join(self.root, 'history', 'space-homing'), exist_ok=True)
        self.write('history/space-homing/log.md', self.HISTORY if text is None else text)

    def test_a_history_location_resolves_by_heading_path(self):
        self.history()
        h = 'history/space-homing/log.md#'
        good = ['placement-route/decision', 'decision', 'decision~2', 'other-route/decision', 'space-homing/other-route/decision',
                'indented-note', 'other-route/indented-note', '2026-10-25--revised', '2026-10-25--revised~2',
                'indented-note/2026-10-25--revised~2', 'placement-route']
        bad = {'placement-route/indented-note': 'no heading "placement-route/indented-note"',
               'decision/other-route': 'no heading', 'decision~3': 'has the heading "decision" only 2 times',
               'placement-route/decision~2': 'has the heading "placement-route/decision" only once',
               'fenced-inner': 'no heading', 'indented-four-is-code': 'no heading', 'hashtag': 'no heading',
               'space-homing/decision': 'no heading',
               # Indented, a heading still nests by its level, so this one is Decision's sibling, not its child.
               'other-route/decision/indented-note': 'no heading'}
        for anchor in good:
            self.write('record/decisions.jsonl', '')
            self.raw('decisions', dec(id='D1', date='2026-12-01', said=h + anchor))
            self.assertEqual(self.rec.check(), [], anchor)
        for anchor, error in bad.items():
            self.write('record/decisions.jsonl', '')
            self.raw('decisions', dec(id='D1', date='2026-12-01', said=h + anchor))
            errors = self.rec.check()
            self.assertTrue(len(errors) == 1 and error in errors[0], (anchor, errors))

    def test_a_history_location_stays_under_history(self):
        self.history()
        for said, error in (('history/../sessions/2026-12-01.md#the-ipad-key', 'said must be'),
                            ('history/space-homing/../space-homing/log.md#decision', 'said must be'),
                            ('history/space-homing/log.md#decision~0', 'said must be'),
                            ('history/space-homing/log.md', 'said must be'),
                            ('history/nowhere.md#decision', 'history/nowhere.md does not exist')):
            self.write('record/decisions.jsonl', '')
            self.raw('decisions', dec(id='D1', date='2026-12-01', said=said))
            errors = self.rec.check()
            self.assertTrue(len(errors) == 1 and error in errors[0], (said, errors))

    def test_cites_are_each_checked_like_said(self):
        self.history()
        self.rec.add(dec(cites=[SAID, 'history/space-homing/log.md#other-route/decision']))
        self.rec.add(finding(cites=['history/space-homing/log.md#decision~2']))
        self.q(code='B', cites=['history/space-homing/log.md#placement-route'])
        with self.assertRaisesRegex(record.Bad, 'cites history/space-homing/log.md#nothing, but .* has no heading'):
            self.rec.add(dec(cites=['history/space-homing/log.md#nothing']))
        self.raw('findings', finding(id='F2', date='2026-12-01', cites=['sessions/2026-12-01.md#nothing', 'elsewhere.md#x']))
        self.assertEqual(self.rec.check(), [
            'record/findings.jsonl:2: cites sessions/2026-12-01.md#nothing, but sessions/2026-12-01.md has no heading "nothing"',
            "record/findings.jsonl:2: cites must be " + record.LOCATIONS + ", not 'elsewhere.md#x'"])

    def test_add_refuses_a_said_in_history(self):
        self.history()
        with self.assertRaisesRegex(record.Bad, 'said must be sessions/<YYYY-MM-DD>.md#<section>, where it was said'):
            self.rec.add(dec(said='history/space-homing/log.md#decision'))

    def test_history_may_repeat_headings(self):
        self.history()
        self.assertEqual(self.rec.check(), [])

    def test_a_committed_history_file_never_changes(self):
        self.history()
        self.commit()
        rel = 'history/space-homing/log.md'
        for changed in (self.HISTORY.replace('First.', 'Second.'), self.HISTORY + '\nMore.\n'):
            self.stage(rel, changed)
            errors = self.rec.check()
            self.assertEqual(errors, [f'{rel}: text in HEAD was changed or removed; a history file never changes; '
                                      + record.FREEZE], changed)
        self.stage(rel, self.HISTORY)
        self.assertEqual(self.rec.check(), [])
        self.git('rm', '-q', 'design/' + rel)
        self.assertEqual(self.rec.check(), [f'{rel}: removed; a history file never changes'])

    def test_a_new_history_file_is_allowed(self):
        self.history()
        self.commit()
        os.makedirs(os.path.join(self.root, 'history', 'note-window'))
        self.stage('history/note-window/log.md', '# Note window\n')
        self.assertEqual(self.rec.check(), [])
        self.assertEqual(self.rec.check(staged=True), [])

    def test_a_history_change_that_skipped_the_hook_is_caught_against_origin_main(self):
        self.history()
        self.commit()
        self.git('update-ref', 'refs/remotes/origin/main', 'HEAD')
        self.write('history/space-homing/log.md', self.HISTORY.replace('First.', 'Second.'))
        self.commit()
        self.assertEqual(self.rec.check(), ['history/space-homing/log.md: text in origin/main was changed or removed; '
                                            'a history file never changes; ' + record.RECOVER])
        self.assertTrue(any('history file never changes' in e for e in self.rec.check(commit='HEAD')))

if __name__ == '__main__':
    unittest.main()
