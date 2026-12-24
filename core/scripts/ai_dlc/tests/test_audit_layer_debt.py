"""Unit tests for ai_dlc.audit_layer_debt.

Rows are in-memory values; a temporary file is used only where the test is about main() reading a
path. Every test requires something to be PRESENT in the answer, so a report that says nothing
fails it: a row that must stay silent is always checked beside one that must be reported.
"""

import calendar
import contextlib
import glob
import importlib
import io
import json
import os
import shutil
import sys
import tempfile
import time
import unittest
from unittest import mock

from ai_dlc import audit_layer_debt as ald

BASE = {"clause": "LC-E4", "subject_digest": "0" * 40, "verdict": "still-additive",
        "recorded_utc": "2026-08-06T00:00:00Z"}
NOW = calendar.timegm((2026, 10, 1, 0, 0, 0))
DEFAULT_REGISTER = "_bmad-output/ai-dlc-update/layer-adjudication-register.jsonl"
USAGE = "usage: audit-layer-debt.sh [--register <file>] [--json]\n"
NO_CONTRADICTIONS = "CONTRADICTS-CORE WITHOUT AN `owed` (0) — every contradicts-core entry declares its debt."


def disarmed(path):
    return ("audit-layer-debt: DISARMED — EXAMINED NOTHING — no register at %s. "
            "This is not 'zero open debts'; nothing was read.\n" % path)


def row(entry, reason="plain", **fields):
    return dict(BASE, entry="extensions/" + entry, reason=reason, **fields)


def seed(spec):
    """The rows of one seed register: each JSON line merged onto BASE."""
    return [dict(BASE, **json.loads(line)) for line in spec.strip().split("\n")]


def report_of(rows, malformed=0, now=NOW):
    return ald.compute_report(rows, malformed, now)


def text_of(rows, malformed=0, now=NOW, path="REG"):
    return list(ald.render_text(report_of(rows, malformed, now), path))


def json_of(rows, malformed=0, now=NOW):
    return json.loads(ald.render_json(report_of(rows, malformed, now)))


def names(items):
    return [i["entry"].split("/")[-1] for i in items]


def section(lines, start, stop):
    """The report's lines from the one opening `start` up to the one opening `stop`."""
    first = next(i for i, l in enumerate(lines) if l.startswith(start))
    last = next(i for i, l in enumerate(lines) if i > first and l.startswith(stop))
    return lines[first:last]


# The seed registers of core/fixtures/layer-debt-due-and-discharge/run.sh, row for row.
DISCHARGE = r'''
{"entry":"extensions/dis.md","reason":"carries an obligation","owed":{"id":"OWED-D1","what":"split X out","closes_when":"after the pull"}}
{"entry":"extensions/dis.md","reason":"Debt discharged. The repath landed.","closes_owed":["OWED-D1"]}
{"entry":"extensions/nom.md","reason":"Debt discharged. The repath landed."}
{"entry":"extensions/str.md","reason":"Debt discharged. The repath landed.","closes_owed":"OWED-D2"}
{"entry":"extensions/emp.md","reason":"Debt discharged. The repath landed.","closes_owed":[]}
{"entry":"extensions/both.md","reason":"Debt discharged. A follow-up split is still deferred.","closes_owed":["OWED-D3"],"owed":{"id":"OWED-B1","what":"refile as an override"}}
{"entry":"extensions/ride.md","reason":"Debt discharged. A follow-up split is still deferred.","closes_owed":["OWED-D3"]}
{"entry":"extensions/clean.md","reason":"additive; core says nothing about this surface"}
{"entry":"extensions/later.md","reason":"The narrowing this row proposes is still deferred to a later pull.","recorded_utc":"2026-08-01T00:00:00Z"}
{"entry":"extensions/later.md","reason":"declaring the migration the earlier row left in prose","recorded_utc":"2026-08-09T00:00:00Z","clause":"LC-O15","subject_digest":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","owed":{"id":"OWED-LATER-1","what":"refile as an override"}}
{"entry":"extensions/never.md","reason":"The narrowing this row proposes is still deferred to a later pull.","recorded_utc":"2026-08-01T00:00:00Z"}
'''

DENIED = r'''
{"entry":"extensions/deny.md","reason":"Verdict recorded. No owed is carried on this entry."}
{"entry":"extensions/keep.md","reason":"Verdict recorded. New owed is carried on this entry."}
{"entry":"extensions/mixed.md","reason":"No owed is declared for the anchor. The split remains deferred to a later pull."}
{"entry":"extensions/nothingtp.md","reason":"Nothing but this reason field is tracking that debt."}
{"entry":"extensions/clause.md","reason":"This entry declares no extends: anchor. The split remains deferred to a later pull."}
{"entry":"extensions/contrast.md","reason":"GAP CLOSED IN THIS COMMIT rather than deferred: added the row with this project's path set."}
{"entry":"extensions/splice.md","reason":"There is no restatement of core clause here, but the narrowing this row proposes is still deferred to a later pull."}
{"entry":"extensions/insteadof.md","reason":"The gap is routed to the push-candidate ledger instead of declared as layer debt."}
'''

NAMED = r'''
{"entry":"extensions/mechname.md","reason":"Core's change is to the failure/remediation protocol, and the remediation EDIT is dispatched by the remediation guard over remediation routing."}
{"entry":"extensions/remnear.md","reason":"Remediation of the anchor is still pending; the remediation guardrail and the remediation edit-queue wait on it."}
{"entry":"extensions/selfmention.md","reason":"audit-layer-debt.sh lists this entry under UNDECLARED on cue 'deferred'."}
{"entry":"extensions/mentionplus.md","reason":"audit-layer-debt.sh lists this entry under UNDECLARED on cue 'deferred'. The split is still deferred to a later pull."}
{"entry":"extensions/scarequote.md","reason":"The split is 'deferred' to a later pull."}
{"entry":"extensions/remcomma.md","reason":"Anchor REMEDIATION, pending operator decision."}
{"entry":"extensions/defscope.md","reason":"route Step 6 now files deferred scope as CO- items and records scope_deferred_items; entry reads sprint-status for routing only"}
{"entry":"extensions/defscoped.md","reason":"the narrowing is deferred scoped-work for S316"}
{"entry":"extensions/deflater.md","reason":"the split is deferred to a later pull"}
'''

WITHDRAW = r'''
{"entry":"extensions/wdrawn.md","reason":"The body-relocation half was NOT re-checked and the debt is therefore left open.","recorded_utc":"2026-08-06T10:00:00Z"}
{"entry":"extensions/wdrawn.md","clause":"LC-E19","reason":"The body-relocation half was NOT re-checked and the debt is therefore left open.","recorded_utc":"2026-08-06T10:00:00Z"}
{"entry":"extensions/keepw.md","reason":"The body-relocation half was NOT re-checked and the debt is therefore left open.","recorded_utc":"2026-08-06T10:00:00Z"}
{"entry":"extensions/wdrawn.md","reason":"Debt discharged. CORRECTION to the earlier row: there is no body-relocation half; that sentence is withdrawn.","recorded_utc":"2026-08-06T10:30:00Z","closes_owed":["OWED-W1"],"withdraws":["2026-08-06T10:00:00Z"]}
{"entry":"extensions/wself.md","reason":"The body-relocation half was NOT re-checked and the debt is therefore left open.","recorded_utc":"2026-08-06T10:00:00Z"}
{"entry":"extensions/wself.md","reason":"The earlier row is withdrawn. The split is still deferred to a later pull.","recorded_utc":"2026-08-06T10:30:00Z","withdraws":["2026-08-06T10:00:00Z"]}
{"entry":"extensions/wx.md","reason":"The split is still deferred to a later pull.","recorded_utc":"2026-08-06T09:00:00Z"}
{"entry":"extensions/wx.md","reason":"withdraws an instant that exists only on another entry","recorded_utc":"2026-08-06T11:00:00Z","withdraws":["2026-08-06T10:00:00Z"]}
{"entry":"extensions/wghost.md","reason":"The split is still deferred to a later pull.","recorded_utc":"2026-08-06T10:00:00Z"}
{"entry":"extensions/wghost.md","reason":"withdraws an instant no row carries","recorded_utc":"2026-08-06T11:00:00Z","withdraws":["2026-08-06T10:00:01Z"]}
{"entry":"extensions/wfwd.md","reason":"withdraws a row written after it","recorded_utc":"2026-08-06T10:00:00Z","withdraws":["2026-08-06T11:00:00Z"]}
{"entry":"extensions/wfwd.md","reason":"The split is still deferred to a later pull.","recorded_utc":"2026-08-06T11:00:00Z"}
{"entry":"extensions/wstr.md","reason":"The split is still deferred to a later pull.","recorded_utc":"2026-08-06T10:00:00Z"}
{"entry":"extensions/wstr.md","reason":"withdraws as a bare string","recorded_utc":"2026-08-06T11:00:00Z","withdraws":"2026-08-06T10:00:00Z"}
{"entry":"extensions/wowed.md","reason":"carries an obligation","recorded_utc":"2026-08-06T10:00:00Z","owed":{"id":"OWED-WO1","what":"split X out"}}
{"entry":"extensions/wowed.md","reason":"the earlier reason is withdrawn","recorded_utc":"2026-08-06T11:00:00Z","withdraws":["2026-08-06T10:00:00Z"]}
'''

CLOSES_BY = r'''
{"entry":"extensions/kjoin.md","reason":"carries an obligation","owed":{"id":"OWED-K-JOIN","what":"split X out","closes_when":"a later register row for this entry names OWED-K-JOIN in closes_owed"}}
{"entry":"extensions/klong.md","reason":"carries an obligation","owed":{"id":"OWED-K-LONG","what":"split X out","closes_when":"validate-gate-manifest.sh reports 914 resolving to a gate-type set that includes retro, AND 921/918/902s/903a have not gained retro as a side effect"}}
{"entry":"extensions/kshort.md","reason":"carries an obligation","owed":{"id":"OWED-K-SHORT","what":"split X out","closes_when":"after the next pull lands"}}
{"entry":"extensions/kdang.md","reason":"carries an obligation","owed":{"id":"OWED-K-DANG","what":"split X out","closes_when":"a later register row for this entry names OWED-K-DANG-V2 in closes_owed"}}
'''


class SeedCase(unittest.TestCase):
    """One seed register, read once per test."""

    SPEC = None

    def setUp(self):
        self.rows = seed(self.SPEC)
        self.report = report_of(self.rows)
        self.lines = list(ald.render_text(self.report, "REG"))
        self.undeclared = names(self.report["undeclared"])

    def assertReported(self, name):
        self.assertIn(name, self.undeclared)

    def assertSilentBeside(self, name, reported):
        """`name` is not filed as undeclared, in a report that does file `reported`."""
        self.assertIn(reported, self.undeclared)
        self.assertNotIn(name, self.undeclared)


class Discharge(SeedCase):
    SPEC = DISCHARGE

    def test_discharge_row_is_not_undeclared(self):
        self.assertSilentBeside("dis.md", "nom.md")

    def test_same_prose_discharging_nothing_is_reported(self):
        self.assertReported("nom.md")

    def test_exactly_three_rows_are_reported(self):
        self.assertEqual(self.undeclared, ["nom.md", "emp.md", "never.md"])
        self.assertIn("UNDECLARED (3) — reason prose reads like an obligation, "
                      "entry declares no `owed`:", self.lines)

    def test_empty_closes_owed_does_not_exempt(self):
        self.assertReported("emp.md")

    def test_string_closes_owed_still_exempts(self):
        self.assertSilentBeside("str.md", "nom.md")

    def test_string_closes_owed_is_still_counted(self):
        self.assertEqual(self.report["mistyped"], 1)
        self.assertIn("MISTYPED_CLOSES_OWED=1 (", self.lines[0])

    def test_row_with_explicit_owed_is_not_undeclared(self):
        self.assertSilentBeside("both.md", "nom.md")

    def test_debt_declared_on_a_discharge_row_stays_open(self):
        self.assertEqual([d["id"] for d in self.report["open"]], ["OWED-B1", "OWED-LATER-1"])
        self.assertIn("OPEN (2) — declared by a row, closed by none:", self.lines)
        self.assertIn("  OWED-B1  [both.md]", self.lines)

    def test_known_cost_obligation_riding_on_a_discharge_is_silent(self):
        self.assertSilentBeside("ride.md", "nom.md")

    def test_row_with_neither_debt_nor_cue_appears_nowhere(self):
        text = "\n".join(self.lines)
        self.assertIn("nom.md", text)
        self.assertNotIn("clean.md", text)

    def test_later_owed_on_the_same_entry_clears_the_row(self):
        self.assertSilentBeside("later.md", "never.md")

    def test_same_prose_on_an_entry_declaring_nothing_is_reported(self):
        self.assertReported("never.md")


class DeniedCue(SeedCase):
    SPEC = DENIED

    def test_denied_cue_is_not_reported(self):
        self.assertSilentBeside("deny.md", "keep.md")

    def test_one_token_from_the_denial_is_reported(self):
        self.assertReported("keep.md")

    def test_denial_is_per_occurrence(self):
        self.assertReported("mixed.md")
        found = next(u for u in self.report["undeclared"] if u["entry"].endswith("mixed.md"))
        self.assertEqual(found["cues"], ["deferred"])

    def test_nothing_is_not_a_negator(self):
        self.assertReported("nothingtp.md")

    def test_negator_in_the_previous_sentence_does_not_reach(self):
        self.assertReported("clause.md")

    def test_rather_than_denies(self):
        self.assertSilentBeside("contrast.md", "keep.md")

    def test_comma_ends_a_clause(self):
        self.assertReported("splice.md")

    def test_semicolon_and_colon_end_a_clause(self):
        for mark in ";:":
            with self.subTest(mark=mark):
                rows = [row("a.md", "There is no restatement%s the split is still deferred." % mark)]
                self.assertEqual(names(report_of(rows)["undeclared"]), ["a.md"])

    def test_negator_after_the_cue_does_not_deny_it(self):
        rows = [row("a.md", "The split is still deferred and no one has taken it.")]
        self.assertEqual(names(report_of(rows)["undeclared"]), ["a.md"])

    def test_instead_of_denies(self):
        self.assertSilentBeside("insteadof.md", "keep.md")

    def test_exactly_five_rows_are_reported(self):
        self.assertEqual(self.undeclared,
                         ["keep.md", "mixed.md", "nothingtp.md", "clause.md", "splice.md"])


class NamedCue(SeedCase):
    SPEC = NAMED

    def test_mechanism_name_is_not_a_cue(self):
        self.assertSilentBeside("mechname.md", "remnear.md")

    def test_remediation_before_any_other_word_is_a_cue(self):
        self.assertReported("remnear.md")

    def test_self_mention_is_not_a_cue(self):
        self.assertSilentBeside("selfmention.md", "mentionplus.md")

    def test_self_mention_does_not_acquit_a_real_cue(self):
        self.assertReported("mentionplus.md")

    def test_scare_quoted_cue_is_reported(self):
        self.assertReported("scarequote.md")

    def test_remediation_before_a_comma_is_a_cue(self):
        self.assertReported("remcomma.md")

    def test_deferred_scope_is_not_a_cue(self):
        self.assertSilentBeside("defscope.md", "defscoped.md")

    def test_deferred_scoped_work_is_a_cue(self):
        self.assertReported("defscoped.md")

    def test_deferred_before_any_other_word_is_a_cue(self):
        self.assertReported("deflater.md")

    def test_exactly_six_rows_are_reported(self):
        self.assertEqual(self.undeclared, ["remnear.md", "mentionplus.md", "scarequote.md",
                                           "remcomma.md", "defscoped.md", "deflater.md"])


class Cues(unittest.TestCase):
    def cues(self, reason):
        found = report_of([row("a.md", reason)])["undeclared"]
        return found[0]["cues"] if found else []

    def test_todo_and_every_spelling_is_lowercased_and_sorted(self):
        self.assertEqual(self.cues("TODO: split. Still owed; a followup, a Follow-up and a debt remain"),
                         ["debt", "follow-up", "followup", "still owed", "todo"])

    def test_plural_self_mention_prefix_is_not_a_cue(self):
        self.assertEqual(self.cues("the report says cues: 'debt' and the split is deferred"), ["deferred"])

    def test_cue_inside_an_identifier_is_not_a_cue(self):
        self.assertEqual(self.cues("test-check18-debt-audit and debt_x leave a TODO"), ["todo"])


class Withdrawals(SeedCase):
    SPEC = WITHDRAW

    def why(self, name):
        return [y for e, _u, _t, y in self.report["bad_withdrawals"] if e.endswith("/" + name)]

    def test_withdrawn_row_and_its_twin_are_not_reported(self):
        self.assertSilentBeside("wdrawn.md", "keepw.md")

    def test_same_instant_on_another_entry_is_reported(self):
        self.assertReported("keepw.md")

    def test_withdrawing_row_keeps_its_own_obligation(self):
        found = [u for u in self.report["undeclared"] if u["entry"].endswith("wself.md")]
        self.assertEqual([u["recorded_utc"] for u in found], ["2026-08-06T10:30:00Z"])

    def test_instant_of_another_entry_does_not_resolve(self):
        self.assertEqual(self.why("wx.md"), ["no record on this entry carries that recorded_utc"])
        self.assertReported("wx.md")

    def test_instant_no_row_carries_does_not_resolve(self):
        self.assertEqual(self.why("wghost.md"), ["no record on this entry carries that recorded_utc"])
        self.assertReported("wghost.md")

    def test_forward_withdrawal_is_refused(self):
        self.assertEqual(self.why("wfwd.md"),
                         ["names a record at or after the withdrawing row's own instant"])
        self.assertReported("wfwd.md")

    def test_string_withdraws_is_refused(self):
        self.assertEqual(self.why("wstr.md"), ["not an array of recorded_utc strings"])
        self.assertReported("wstr.md")

    def test_text_section_names_all_four(self):
        found = section(self.lines, "WITHDRAWALS THAT RESOLVE TO NOTHING (4)", "CONTRADICTS-CORE")
        self.assertEqual([l.split()[0] for l in found[1:5]],
                         ["wx.md", "wghost.md", "wfwd.md", "wstr.md"])
        self.assertEqual(found[1], "  %-44s 2026-08-06T11:00:00Z  withdraws 2026-08-06T10:00:00Z — "
                                   "no record on this entry carries that recorded_utc" % "wx.md")

    def test_json_carries_all_four(self):
        found = json_of(self.rows)["unresolved_withdrawals"]
        self.assertEqual(names(found), ["wx.md", "wghost.md", "wfwd.md", "wstr.md"])
        self.assertEqual(found[1], {"entry": "extensions/wghost.md",
                                    "recorded_utc": "2026-08-06T11:00:00Z",
                                    "names": "2026-08-06T10:00:01Z",
                                    "why": "no record on this entry carries that recorded_utc"})

    def test_withdrawing_prose_leaves_the_declared_debt_open(self):
        self.assertEqual([d["id"] for d in self.report["open"]], ["OWED-WO1"])

    def test_register_without_withdraws_prints_no_section(self):
        text = "\n".join(text_of(seed(DISCHARGE)))
        self.assertIn("OWED-B1", text)
        self.assertNotIn("WITHDRAWALS", text)
        self.assertNotIn("withdraw", text)
        doc = json_of(seed(DISCHARGE))
        self.assertEqual(sorted(doc), ["contradicts_core_unowed", "malformed", "mistyped_closes_owed",
                                       "open", "rows", "undeclared"])

    def test_same_instant_as_the_withdrawing_row_is_refused(self):
        report = report_of([row("a.md", "still deferred", withdraws=[BASE["recorded_utc"]])])
        self.assertEqual(report["bad_withdrawals"][0][3],
                         "names a record at or after the withdrawing row's own instant")
        self.assertEqual(names(report["undeclared"]), ["a.md"])

    def test_non_string_member_is_refused_and_cut_at_sixty(self):
        value = ["x" * 80, 5]
        report = report_of([row("a.md", withdraws=value), row("b.md", withdraws=[5])])
        shown = [t for _e, _u, t, _y in report["bad_withdrawals"]]
        self.assertEqual(shown, ["['" + "x" * 58, "[5]"])
        self.assertEqual(len(shown[0]), 60)

    def test_empty_withdraws_retracts_nothing_and_is_not_an_error(self):
        report = report_of([row("a.md", "still deferred", withdraws=[])])
        self.assertEqual(report["bad_withdrawals"], [])
        self.assertEqual(names(report["undeclared"]), ["a.md"])


class ClosesBy(SeedCase):
    SPEC = CLOSES_BY
    JOIN = "      closes by: the register join, when a later row names this id in closes_owed"
    PROSE = "      closes by: a prose condition nothing evaluates; re-read it by hand"

    def debt(self, owed_id):
        first = next(i for i, l in enumerate(self.lines) if l.startswith("  %s  [" % owed_id))
        last = next(i for i, l in enumerate(self.lines) if i > first and l.startswith("      opened: "))
        return self.lines[first:last + 1]

    def test_own_id_is_the_join(self):
        self.assertIn(self.JOIN, self.debt("OWED-K-JOIN"))

    def test_condition_about_a_script_is_prose(self):
        self.assertIn(self.PROSE, self.debt("OWED-K-LONG"))

    def test_short_condition_is_prose(self):
        self.assertIn(self.PROSE, self.debt("OWED-K-SHORT"))

    def test_id_extending_this_one_is_prose(self):
        self.assertIn(self.PROSE, self.debt("OWED-K-DANG"))

    def test_id_ending_in_this_one_is_prose(self):
        self.lines = text_of([row("a.md", owed={"id": "OWED-A", "what": "w", "closes_when": "names X-OWED-A"})])
        self.assertIn(self.PROSE, self.debt("OWED-A"))

    def test_empty_closes_when_prints_neither_line(self):
        for owed in ({"id": "OWED-E", "what": "w", "closes_when": ""}, {"id": "OWED-E", "what": "w"}):
            with self.subTest(owed=owed):
                self.lines = text_of([row("e.md", owed=owed)])
                self.assertEqual(self.debt("OWED-E"), ["  OWED-E  [e.md]", "      what: w",
                                                       "      opened: 2026-08-06T00:00:00Z"])


class Parsing(unittest.TestCase):
    def test_malformed_line_is_counted_and_the_rest_read(self):
        rows, malformed = ald.parse_register(['{"entry": "a"}\n', "{not json\n", '{"entry": "b"}'])
        self.assertEqual((rows, malformed), ([{"entry": "a"}, {"entry": "b"}], 1))
        self.assertEqual(text_of([], malformed=2)[0], "LAYER DEBT  register=REG  rows=0  MALFORMED=2")

    def test_blank_line_is_neither_a_row_nor_malformed(self):
        self.assertEqual(ald.parse_register(["\n", " \t \n", ' {"entry": "a"} \n', ""]),
                         ([{"entry": "a"}], 0))

    def test_unicode_line_separators_do_not_split_a_row(self):
        for mark in ("\u2028", "\u2029", "\u0085"):
            with self.subTest(mark=ascii(mark)):
                raw = json.dumps(row("a.md", "one%stwo" % mark), ensure_ascii=False)
                self.assertIn(mark, raw)
                rows, malformed = ald.parse_register(io.StringIO(raw + "\n" + raw + "\n"))
                self.assertEqual(([r["reason"] for r in rows], malformed), (["one%stwo" % mark] * 2, 0))


class Future(unittest.TestCase):
    def at(self, seconds):
        return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(NOW + seconds))

    def test_allowance_is_three_hundred_seconds_inclusive(self):
        rows = [row("at300.md", recorded_utc=self.at(300)), row("at301.md", recorded_utc=self.at(301))]
        self.assertEqual(ald.future_rows(rows, NOW), [("extensions/at301.md", self.at(301))])

    def test_text_section(self):
        lines = text_of([row("late.md", recorded_utc=self.at(301))])
        self.assertEqual(lines[0], "LAYER DEBT  register=REG  rows=1  FUTURE=1")
        self.assertEqual(section(lines, "FUTURE", "OPEN"), [
            "FUTURE recorded_utc (1) — later than this run by more than 300s; "
            "a later correct record sorts before it:",
            "  %-44s %s" % ("late.md", self.at(301)),
            "",
            "  Append a corrected row stamped from `date -u`; the register is append-only.",
            ""])

    def test_json_key_is_present_only_with_a_future_row(self):
        self.assertEqual(json_of([row("late.md", recorded_utc=self.at(301))])["future_recorded_utc"],
                         [{"entry": "extensions/late.md", "recorded_utc": self.at(301)}])
        doc = json_of([row("fine.md", recorded_utc=self.at(300))])
        self.assertEqual(doc["rows"], 1)
        self.assertNotIn("future_recorded_utc", doc)

    def test_unplaceable_instants_are_not_future(self):
        rows = [row("n.md", recorded_utc=None), row("i.md", recorded_utc=99999999999),
                row("d.md", recorded_utc="2099-01-01"), row("z.md", recorded_utc="2099-01-01T00:00:00Z")]
        self.assertEqual(ald.future_rows(rows, NOW), [("extensions/z.md", "2099-01-01T00:00:00Z")])

    def test_missing_entry_reads_as_empty(self):
        self.assertEqual(ald.future_rows([{"recorded_utc": self.at(301)},
                                          {"recorded_utc": self.at(301), "entry": None}], NOW),
                         [("", self.at(301))] * 2)


class Debts(unittest.TestCase):
    def owed(self, owed_id, **fields):
        return dict({"id": owed_id, "what": "w"}, **fields)

    def test_closes_owed_neither_string_nor_list_closes_nothing(self):
        report = report_of([row("a.md", owed=self.owed("OWED-A")),
                            row("b.md", "still deferred", closes_owed={"OWED-A": 1}),
                            row("c.md", "still deferred", closes_owed=7)])
        self.assertEqual([d["id"] for d in report["open"]], ["OWED-A"])
        self.assertEqual(report["mistyped"], 2)
        self.assertEqual(names(report["undeclared"]), ["b.md", "c.md"])

    def test_list_closes_every_member_and_leaves_the_rest(self):
        report = report_of([row("a.md", owed=self.owed("OWED-%d" % n)) for n in (1, 2, 3)]
                           + [row("a.md", closes_owed=["OWED-1", "OWED-3"])])
        self.assertEqual([d["id"] for d in report["open"]], ["OWED-2"])

    def test_owed_without_an_id_declares_nothing_but_is_not_undeclared_prose(self):
        report = report_of([row("noid.md", "still deferred", owed={"what": "w"}),
                            row("empty.md", "still deferred", owed={"id": ""}),
                            row("base.md", "still deferred")])
        self.assertEqual(report["open"], [])
        self.assertEqual(names(report["undeclared"]), ["base.md"])

    def test_owed_that_is_not_an_object_leaves_the_prose_reported(self):
        report = report_of([row("s.md", "still deferred", owed="OWED-S")])
        self.assertEqual((report["open"], names(report["undeclared"])), ([], ["s.md"]))

    def test_missing_what_reads_as_empty(self):
        self.assertEqual(report_of([row("a.md", owed={"id": "OWED-A"})])["open"][0]["what"], "")

    def test_json_escapes_non_ascii_text(self):
        text = ald.render_json(report_of([row("a.md", owed=self.owed("OWED-A", what="caf\u00e9"))]))
        self.assertIn('"what": "caf\\u00e9"', text)

    def test_first_declaration_of_an_id_wins(self):
        report = report_of([row("first.md", owed=self.owed("OWED-A", what="one")),
                            row("second.md", owed=self.owed("OWED-A", what="two"))])
        self.assertEqual([(d["entry"], d["what"]) for d in report["open"]],
                         [("extensions/first.md", "one")])

    def test_open_is_sorted_by_instant_then_id(self):
        report = report_of([
            row("a.md", owed=self.owed("OWED-A"), recorded_utc="2026-08-09T00:00:00Z"),
            row("c.md", owed=self.owed("OWED-C"), recorded_utc="2026-08-01T00:00:00Z"),
            row("b.md", owed=self.owed("OWED-B"), recorded_utc="2026-08-01T00:00:00Z")])
        self.assertEqual([d["id"] for d in report["open"]], ["OWED-B", "OWED-C", "OWED-A"])

    def test_entry_name_is_cut_at_forty_four_characters(self):
        lines = text_of([row("n" * 50 + ".md", "still deferred")])
        self.assertIn("  " + "n" * 44 + " still-additive   cues: deferred", lines)


class Contradictions(unittest.TestCase):
    def core(self, entry, **fields):
        return row(entry, verdict="contradicts-core", **fields)

    def test_reported_without_an_owed_and_not_with_one(self):
        rows = [self.core("bare.md"), self.core("kept.md"),
                row("kept.md", owed={"id": "OWED-K", "what": "w"})]
        self.assertEqual(report_of(rows)["unowned"], [("LC-E4", "extensions/bare.md")])
        lines = text_of(rows)
        at = lines.index("CONTRADICTS-CORE WITHOUT AN `owed` (1) — a ruling nothing will surface again:")
        self.assertEqual(lines[at + 1], "  LC-E4            extensions/bare.md")
        self.assertEqual(json_of(rows)["contradicts_core_unowed"],
                         [{"clause": "LC-E4", "entry": "extensions/bare.md"}])

    def test_owed_on_every_ruling_reads_zero(self):
        self.assertEqual(text_of([self.core("k.md", owed={"id": "OWED-K"})])[-1], NO_CONTRADICTIONS)

    def test_owed_under_another_clause_does_not_answer(self):
        rows = [self.core("a.md"), row("a.md", clause="LC-O15", owed={"id": "OWED-K", "what": "w"})]
        self.assertEqual(report_of(rows)["unowned"], [("LC-E4", "extensions/a.md")])

    def test_null_clause_reads_as_empty_and_its_owed_does_not_answer(self):
        rows = [self.core("a.md", clause=None), self.core("b.md", clause=None, owed={"id": "OWED-K"})]
        self.assertEqual(report_of(rows)["unowned"],
                         [("", "extensions/a.md"), ("", "extensions/b.md")])

    def test_owed_without_an_id_does_not_answer(self):
        self.assertEqual(report_of([self.core("a.md", owed={"what": "w"})])["unowned"],
                         [("LC-E4", "extensions/a.md")])


class Citations(unittest.TestCase):
    def reported(self, *reasons):
        """Which of the citing rows are reported, in a register declaring OWED-C1 (discharged)."""
        rows = [row("decl.md", owed={"id": "OWED-C1", "what": "w"}),
                row("decl.md", closes_owed=["OWED-C1"]), row("base.md", "still deferred")]
        rows += [row("r%d.md" % n, reason) for n, reason in enumerate(reasons)]
        found = names(report_of(rows)["undeclared"])
        self.assertEqual(found[0], "base.md")
        return found[1:]

    def test_citing_a_declared_id_acquits_and_an_undeclared_one_does_not(self):
        self.assertEqual(self.reported("Tracked under OWED-C1; a narrowing is still owed.",
                                       "Tracked under OWED-C2; a narrowing is still owed.",
                                       "Tracked under OWED-C1-B; a narrowing is still owed."),
                         ["r1.md", "r2.md"])

    def test_each_negator_denies_the_citation(self):
        self.assertEqual(self.reported("There is no handle in OWED-C1, and a split is still owed.",
                                       "This is not tracked under OWED-C1 and a split is still owed.",
                                       "Kept here rather than under OWED-C1. A split is still owed.",
                                       "Kept here instead of under OWED-C1. A split is still owed.",
                                       "This is never tracked under OWED-C1. A split is still owed."),
                         ["r0.md", "r1.md", "r2.md", "r3.md"])

    def test_the_bound_is_the_sentence_not_the_comma(self):
        self.assertEqual(self.reported("Separately and not part of this verdict, OWED-C1. A split is deferred.",
                                       "This is not new. See OWED-C1, a split is deferred."),
                         ["r0.md"])

    def test_semicolon_and_colon_end_a_sentence(self):
        self.assertEqual(self.reported("Not a copy; OWED-C1 tracks the debt.",
                                       "Not a copy: OWED-C1 tracks the debt.",
                                       "Not a copy, OWED-C1 tracks the debt."),
                         ["r2.md"])

    def test_negator_after_the_mention_does_not_deny_it(self):
        self.assertEqual(self.reported("See OWED-C1 which is not closed. debt",
                                       "Not in OWED-C1 which is closed. debt"), ["r1.md"])

    def test_a_longer_id_ending_in_a_declared_one_is_not_a_citation(self):
        self.assertEqual(self.reported("PRE-OWED-C1 debt", "OWED-C1 debt"), ["r0.md"])

    def test_one_clean_mention_is_enough(self):
        self.assertEqual(self.reported("Not under OWED-C1. See OWED-C1; a split is deferred.",
                                       "Not under OWED-C1. Not in OWED-C1; a split is deferred."),
                         ["r1.md"])

    def test_ids_are_tried_longest_first_and_taken_literally(self):
        pattern = ald.cited_pattern({"OWED-C": {}, "OWED-C:B": {}, "OWED.D": {}})
        self.assertEqual(pattern.findall("OWED-C:B, OWED-C, OWED.D, OWEDxD, OWED-C-X"),
                         ["OWED-C:B", "OWED-C", "OWED.D"])

    def test_no_declaration_means_no_pattern(self):
        self.assertIsNone(ald.cited_pattern({}))
        self.assertEqual(names(report_of([row("a.md", "OWED-C1 is still owed")])["undeclared"]), ["a.md"])


# One register reaching every section of the report, and its whole output in both forms.
FULL = "\n".join([
    json.dumps(row("alpha.md", owed={"id": "OWED-A", "what": "split X out",
                                     "closes_when": "a later row names OWED-A in closes_owed"})),
    json.dumps(row("beta.md", "Debt discharged.", closes_owed="OWED-Z")),
    json.dumps(row("gamma.md", "The split is still deferred.")),
    "{not json",
    "",
    json.dumps(row("delta.md", recorded_utc="2030-01-01T00:00:00Z")),
    json.dumps(row("epsilon.md", withdraws="2026-08-01T00:00:00Z")),
    json.dumps(row("zeta.md", verdict="contradicts-core")),
]) + "\n"

FULL_TEXT = """\
LAYER DEBT  register=REG  rows=6  MALFORMED=1  FUTURE=1  MISTYPED_CLOSES_OWED=1 (coerced to a list for this run; the schema says array — fix the row)

FUTURE recorded_utc (1) — later than this run by more than 300s; a later correct record sorts before it:
  delta.md                                     2030-01-01T00:00:00Z

  Append a corrected row stamped from `date -u`; the register is append-only.

OPEN (1) — declared by a row, closed by none:
  OWED-A  [alpha.md]
      what: split X out
      closes when: a later row names OWED-A in closes_owed
      closes by: the register join, when a later row names this id in closes_owed
      opened: 2026-08-06T00:00:00Z

UNDECLARED (1) — reason prose reads like an obligation, entry declares no `owed`:
  gamma.md                                     still-additive   cues: deferred

  These are the migration backlog: re-record each with an `owed` object so it can be
  enumerated and closed. A prose obligation is invisible to every reader but a grep.

WITHDRAWALS THAT RESOLVE TO NOTHING (1) — honoured by no arm; the named row is still read:
  epsilon.md                                   2026-08-06T00:00:00Z  withdraws '2026-08-01T00:00:00Z' — not an array of recorded_utc strings

  `withdraws` names the `recorded_utc` of an EARLIER record on the SAME entry. Append a
  corrected row; the register is append-only, so the bad value cannot be edited away.

CONTRADICTS-CORE WITHOUT AN `owed` (1) — a ruling nothing will surface again:
  LC-E4            extensions/zeta.md

  A `contradicts-core` verdict is the one judgement no detector can re-derive, and it is
  keyed on a subject_digest that expires the next time the entry or its hooked core file
  moves. After that the ruling is not overwritten — it is unaddressable, and no later row
  disagrees with it because later rows carry different digests. `owed` is the only handle
  in this register that survives a digest change, because the debt join never reads one.
  Declare an `owed` on the entry naming the migration, or — if the conflict was already
  resolved rather than deferred — record that resolution, so the ruling stops reading as
  live work nobody is doing.
"""

FULL_JSON = """\
{
 "open": [
  {
   "id": "OWED-A",
   "what": "split X out",
   "closes_when": "a later row names OWED-A in closes_owed",
   "entry": "extensions/alpha.md",
   "opened": "2026-08-06T00:00:00Z"
  }
 ],
 "undeclared": [
  {
   "entry": "extensions/gamma.md",
   "recorded_utc": "2026-08-06T00:00:00Z",
   "verdict": "still-additive",
   "cues": [
    "deferred"
   ]
  }
 ],
 "rows": 6,
 "malformed": 1,
 "mistyped_closes_owed": 1,
 "contradicts_core_unowed": [
  {
   "clause": "LC-E4",
   "entry": "extensions/zeta.md"
  }
 ],
 "unresolved_withdrawals": [
  {
   "entry": "extensions/epsilon.md",
   "recorded_utc": "2026-08-06T00:00:00Z",
   "names": "'2026-08-01T00:00:00Z'",
   "why": "not an array of recorded_utc strings"
  }
 ],
 "future_recorded_utc": [
  {
   "entry": "extensions/delta.md",
   "recorded_utc": "2030-01-01T00:00:00Z"
  }
 ]
}
"""

EMPTY_TEXT = """\
LAYER DEBT  register=REG  rows=0

OPEN (0) — no row declares an undischarged `owed` object.

UNDECLARED (0) — no row's prose reads like an undeclared obligation.

CONTRADICTS-CORE WITHOUT AN `owed` (0) — every contradicts-core entry declares its debt.
"""


class WholeReport(unittest.TestCase):
    maxDiff = None

    def test_full_text(self):
        rows, malformed = ald.parse_register(io.StringIO(FULL))
        self.assertEqual("\n".join(text_of(rows, malformed)) + "\n", FULL_TEXT)

    def test_full_json(self):
        rows, malformed = ald.parse_register(io.StringIO(FULL))
        self.assertEqual(ald.render_json(report_of(rows, malformed)) + "\n", FULL_JSON)

    def test_empty_text(self):
        self.assertEqual("\n".join(text_of([])) + "\n", EMPTY_TEXT)


class MainCase(unittest.TestCase):
    """main(argv) with a fixed clock, in a temporary project root that holds no register.

    The caller's AI_DLC_* and CLAUDE_PROJECT_DIR are cleared and the cwd is the temporary root;
    both are put back after each test.
    """

    maxDiff = None

    def setUp(self):
        self.tmp = os.path.realpath(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp)
        self.default = os.path.join(self.tmp, DEFAULT_REGISTER)
        self.addCleanup(os.chdir, os.getcwd())
        os.chdir(self.tmp)
        self.start(mock.patch.dict(os.environ))
        for name in list(os.environ):
            if name.startswith("AI_DLC_") or name == "CLAUDE_PROJECT_DIR":
                del os.environ[name]
        os.environ.update(AI_DLC_PROJECT_ROOT=self.tmp, PWD=self.tmp)
        self.start(mock.patch("time.time", return_value=float(NOW)))

    def start(self, patch):
        patch.start()
        self.addCleanup(patch.stop)

    def write(self, content, path="reg.jsonl"):
        """Write a register: rows, text or bytes. Returns its absolute path."""
        path = os.path.join(self.tmp, path)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        if isinstance(content, list):
            content = "".join(json.dumps(r) + "\n" for r in content)
        if isinstance(content, str):
            content = content.encode("utf-8")
        with open(path, "wb") as fh:
            fh.write(content)
        return path

    def run_main(self, *argv, main=None):
        """(status, stdout, stderr); the status is the exception when main() raises one."""
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            try:
                status = (main or ald.main)(list(argv))
            except Exception as exc:
                status = exc
        return status, out.getvalue(), err.getvalue()

    def assertRaisedAfter(self, result, kind, printed):
        self.assertIsInstance(result[0], kind)
        self.assertEqual(result[1:], (printed, ""))


class MainArguments(MainCase):
    def test_readable_register_as_text(self):
        path = self.write(FULL)
        self.assertEqual(self.run_main("--register", path),
                         (0, FULL_TEXT.replace("register=REG", "register=" + path), ""))

    def test_readable_register_as_json(self):
        path = self.write(FULL)
        self.assertEqual(self.run_main("--register", path, "--json"), (0, FULL_JSON, ""))
        self.assertEqual(self.run_main("--json", "--register", path), (0, FULL_JSON, ""))

    def test_absent_register(self):
        path = os.path.join(self.tmp, "none.jsonl")
        self.assertEqual(self.run_main("--register", path), (2, "", disarmed(path)))

    def test_help(self):
        for argv in (["-h"], ["--help"], ["--json", "-h", "--bogus"]):
            with self.subTest(argv=argv):
                self.assertEqual(self.run_main(*argv), (2, "", USAGE))

    def test_unexpected_argument(self):
        for argv, named in ((["--bogus"], "--bogus"), (["--bogus", "-h"], "--bogus"), ([""], ""),
                            (["--register=x"], "--register=x"), (["--json", "x"], "x")):
            with self.subTest(argv=argv):
                self.assertEqual(self.run_main(*argv),
                                 (2, "", "audit-layer-debt: unexpected argument '%s'\n" % named))

    def test_register_without_a_value_prints_nothing(self):
        path = self.write(FULL)
        self.assertEqual(self.run_main("--register"), (2, "", ""))
        self.assertEqual(self.run_main("--register", path, "--register"), (2, "", ""))

    def test_no_register_or_an_empty_one_reads_the_default(self):
        self.assertEqual(self.run_main(), (2, "", disarmed(self.default)))
        self.assertEqual(self.run_main("--register", ""), (2, "", disarmed(self.default)))
        self.write("", DEFAULT_REGISTER)
        expected = (0, EMPTY_TEXT.replace("register=REG", "register=" + self.default), "")
        self.assertEqual(self.run_main(), expected)
        self.assertEqual(self.run_main("--register", ""), expected)

    def test_register_takes_the_next_argument_whatever_it_is(self):
        self.assertEqual(self.run_main("--register", "--json"), (2, "", disarmed("--json")))

    def test_last_register_wins(self):
        path, absent = self.write(FULL), os.path.join(self.tmp, "none.jsonl")
        self.assertEqual(self.run_main("--register", absent, "--register", path, "--json"),
                         (0, FULL_JSON, ""))
        self.assertEqual(self.run_main("--register", path, "--register", absent),
                         (2, "", disarmed(absent)))

    def test_relative_path_is_taken_from_the_cwd_and_printed_as_given(self):
        self.write("", "sub/reg.jsonl")
        os.chdir(os.path.join(self.tmp, "sub"))
        self.assertEqual(self.run_main("--register", "./reg.jsonl"),
                         (0, EMPTY_TEXT.replace("register=REG", "register=./reg.jsonl"), ""))

    def test_directory_is_no_register(self):
        self.assertEqual(self.run_main("--register", self.tmp), (2, "", disarmed(self.tmp)))

    def test_closed_stderr_keeps_the_status(self):
        with mock.patch("sys.stderr", None):
            self.assertEqual(ald.main(["--bogus"]), 2)
            self.assertEqual(ald.main(["--register", os.path.join(self.tmp, "none.jsonl")]), 2)

    def test_register_is_opened_as_utf8(self):
        path = self.write(FULL)
        with mock.patch("builtins.open", wraps=open) as opened:
            self.assertEqual(self.run_main("--register", path)[0], 0)
        self.assertEqual([c.kwargs.get("encoding") for c in opened.call_args_list if c.args[0] == path], ["utf-8"])

    def test_messages_reach_a_real_stream_as_utf8_with_argument_bytes_unchanged(self):
        raw = io.BytesIO()
        with mock.patch("sys.stderr", io.TextIOWrapper(raw, encoding="ascii")):
            self.assertEqual(ald.main(["--register", "/none/\udcff"]), 2)
            self.assertEqual(raw.getvalue(),
                             disarmed("/none/\udcff").encode("utf-8", "surrogateescape"))


class MainKeptCrashes(MainCase):
    """Inputs that end in a traceback, carried over as they are, with what is printed before it."""

    def test_unreadable_register(self):
        path = self.write(FULL)
        with mock.patch("builtins.open", side_effect=PermissionError(13, "Permission denied", path)):
            self.assertRaisedAfter(self.run_main("--register", path), PermissionError, "")

    def test_register_that_is_not_utf8(self):
        path = self.write(b'{"entry": "\xff"}\n')
        self.assertRaisedAfter(self.run_main("--register", path), UnicodeDecodeError, "")

    def test_row_that_is_not_an_object(self):
        path = self.write("[1]\n")
        self.assertRaisedAfter(self.run_main("--register", path), AttributeError, "")

    def test_null_entry_on_an_open_row(self):
        path = self.write([dict(row("x"), entry=None, owed={"id": "OWED-N", "what": "w"})])
        self.assertRaisedAfter(self.run_main("--register", path), AttributeError,
                               "LAYER DEBT  register=%s  rows=1\n\n"
                               "OPEN (1) — declared by a row, closed by none:\n" % path)
        status, out, err = self.run_main("--register", path, "--json")
        self.assertEqual((status, err), (0, ""))
        self.assertEqual([(d["id"], d["entry"]) for d in json.loads(out)["open"]], [("OWED-N", None)])

    def test_null_entry_on_an_undeclared_row(self):
        path = self.write([dict(row("x", "still deferred"), entry=None)])
        self.assertRaisedAfter(self.run_main("--register", path), AttributeError,
                               "LAYER DEBT  register=%s  rows=1\n\n"
                               "OPEN (0) — no row declares an undischarged `owed` object.\n\n"
                               "UNDECLARED (1) — reason prose reads like an obligation, "
                               "entry declares no `owed`:\n" % path)
        status, out, err = self.run_main("--register", path, "--json")
        self.assertEqual((status, err), (0, ""))
        self.assertEqual([u["cues"] for u in json.loads(out)["undeclared"]], [["deferred"]])

    def test_closes_when_that_is_not_a_string(self):
        path = self.write([row("a.md", owed={"id": "OWED-N", "what": "w", "closes_when": 5})])
        self.assertRaisedAfter(self.run_main("--register", path), TypeError,
                               "LAYER DEBT  register=%s  rows=1\n\n"
                               "OPEN (1) — declared by a row, closed by none:\n"
                               "  OWED-N  [a.md]\n      what: w\n      closes when: 5\n" % path)

    def test_values_that_stop_the_report_before_it_starts(self):
        cases = {
            "non-string reason": [row("a.md", 5)],
            "integer owed.id": [row("a.md", owed={"id": 7})],
            "object inside closes_owed": [row("a.md", closes_owed=[{}])],
            "null beside a string recorded_utc": [
                row("a.md", owed={"id": "OWED-1"}, recorded_utc=None),
                row("a.md", owed={"id": "OWED-2"})],
        }
        for name, rows in cases.items():
            for extra in ([], ["--json"]):
                with self.subTest(name=name, extra=extra):
                    path = self.write(rows)
                    self.assertRaisedAfter(self.run_main("--register", path, *extra), TypeError, "")


class MainRoot(MainCase):
    """The default register's root, in order, from a copy of the package outside any project."""

    def setUp(self):
        super().setUp()
        # Only markers inside the temporary tree count, wherever TMPDIR happens to be.
        for name in ("exists", "isdir"):
            real = getattr(os.path, name)
            self.start(mock.patch("os.path." + name, side_effect=lambda path, real=real: real(path) and not (
                str(path).endswith((".git", ".claude", "core/skills/ai-dlc"))
                and not str(path).startswith(self.tmp + "/"))))
        self.lib = os.path.join(self.tmp, "lib")
        os.makedirs(os.path.join(self.lib, "ai_dlc"))
        for name in glob.glob(os.path.join(os.path.dirname(os.path.abspath(ald.__file__)), "*.py")):
            shutil.copy(name, os.path.join(self.lib, "ai_dlc"))
        self.main = self.load_copy()
        self.named = os.path.join(self.tmp, "named")
        self.cwd = os.path.join(self.tmp, "cwd")
        os.makedirs(os.path.join(self.cwd, ".claude"))

    def load_copy(self):
        """main() of the copied module, imported under the package's own name and then put back."""
        def loaded():
            return {n: m for n, m in sys.modules.items() if n.split(".")[0] == "ai_dlc"}
        saved = loaded()
        for name in saved:
            del sys.modules[name]
        sys.path.insert(0, self.lib)
        try:
            importlib.invalidate_caches()
            module = importlib.import_module("ai_dlc.audit_layer_debt")
        finally:
            sys.path.remove(self.lib)
            for name in loaded():
                del sys.modules[name]
            sys.modules.update(saved)
        self.assertTrue(module.__file__.startswith(self.lib))
        return module.main

    def assertRoot(self, expected, cwd, **env):
        os.chdir(cwd)
        del os.environ["AI_DLC_PROJECT_ROOT"]
        os.environ.update(env, PWD=cwd)
        self.assertEqual(self.run_main(main=self.main),
                         (2, "", disarmed("%s/%s" % (expected, DEFAULT_REGISTER))))

    def test_named_root_is_first(self):
        os.mkdir(os.path.join(self.lib, ".claude"))
        self.assertRoot("/given", self.cwd, AI_DLC_PROJECT_ROOT="/given", CLAUDE_PROJECT_DIR=self.named)

    def test_script_location_is_second(self):
        os.mkdir(os.path.join(self.lib, ".claude"))
        self.assertRoot(self.lib, self.cwd, CLAUDE_PROJECT_DIR=self.named)

    def test_claude_project_dir_is_third(self):
        self.assertRoot(self.named, self.cwd, CLAUDE_PROJECT_DIR=self.named)

    def test_cwd_is_fourth(self):
        self.assertRoot(self.cwd, self.cwd)

    def test_nothing_resolved_is_nonexistent(self):
        self.assertRoot("/nonexistent", self.tmp)
