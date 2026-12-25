package shard

import (
	"strings"
	"testing"
)

// TestPartRoNameClusterForms asks every form the grammar reads as a pytest run (partRunIsPytest, partRunBarePytest,
// partRunWrap, the chain and quoted readings, and the texts partRunArgs and partRunOverride take arguments from) twice:
// `{}` holding a `-k` cluster is refused, and holding one without `-k` it is accepted.
func TestPartRoNameClusterForms(t *testing.T) {
	conv := PartRoConventions{Readable: true, Text: []byte("Canonical `pytest rebalancer/tests` or `./tools/run-all --fast -- <pytest args>`.\n")}
	for _, c := range []struct{ name, run string }{
		// partRunIsPytest: the command word
		{"pytest", "`pytest {}`"},
		{"py.test", "`py.test {}`"},
		{"by path", "`/v/bin/pytest {}`"},
		{"after an assignment", "`A=1 pytest {}`"},
		{"python -m", "`python -m pytest {}`"},
		{"python3 -m", "`python3 -m pytest {}`"},
		{"python -m py.test", "`python -m py.test {}`"},
		{"interpreter by path with options", "`/v/bin/python3.12 -u -X dev -W error -m pytest {}`"},
		{"uv run", "`uv run pytest {}`"},
		{"poetry run", "`poetry run pytest {}`"},
		{"launcher exec", "`pdm exec pytest {}`"},
		{"launcher run with an option", "`uv run --frozen pytest {}`"},
		{"launcher run by path", "`uv run .venv/bin/pytest {}`"},
		{"launcher run python -m", "`uv run python -m pytest {}`"},
		{"coverage run -m", "`coverage run -m pytest {}`"},
		// partRunBarePytest: a pytest word behind another program
		{"prefix program", "`timeout 600 pytest {}`"},
		{"env", "`env A=1 pytest {}`"},
		{"uvx", "`uvx pytest {}`"},
		{"launcher option with a value", "`uv run --with x pytest {}`"},
		{"prefix before python -m", "`timeout 600 python -m pytest {}`"},
		{"after a pipe", "`cat x | xargs pytest {}`"},
		// partRunWrap: a declared wrapper
		{"declared wrapper", "`./tools/run-all --fast -- {}`"},
		{"declared wrapper by path", "`/w/tools/run-all --fast -- {}`"},
		{"declared wrapper behind an interpreter", "`bash tools/run-all --fast -- {}`"},
		// chain: any command of the span
		{"after cd", "`cd rebalancer && pytest {}`"},
		{"after another command", "`make docs; pytest {}`"},
		{"after or", "`make docs || pytest {}`"},
		{"second pytest", "`pytest && pytest {}`"},
		{"subshell", "`(pytest {})`"},
		{"group", "`{ pytest {}; }`"},
		{"after a redirection", "`pytest > out.txt {}`"},
		// quoted: a quoted command, at any depth
		{"bash -c", "`bash -c \"pytest {}\"`"},
		{"bash -lc after cd", "`bash -lc \"cd rebalancer && pytest {}\"`"},
		{"ssh single quotes", "`ssh host 'pytest {}'`"},
		{"nested quotes", "`bash -c \"ssh host 'pytest {}'\"`"},
		{"nested escaped quotes", "`bash -c \"ssh host \\\"pytest {}\\\"\"`"},
		// arguments pytest takes from elsewhere
		{"PYTEST_ADDOPTS", "`PYTEST_ADDOPTS={} pytest`"},
		{"PYTEST_ADDOPTS quoted", "`PYTEST_ADDOPTS=\"-q {}\" pytest`"},
		{"PYTEST_ADDOPTS set before", "`PYTEST_ADDOPTS={}; pytest`"},
		{"PYTEST_ADDOPTS exported", "`export PYTEST_ADDOPTS={} && pytest`"},
		{"-o addopts", "`pytest -o addopts={}`"},
		{"-oaddopts", "`pytest -oaddopts={}`"},
		{"--override-ini addopts", "`pytest --override-ini addopts={}`"},
		{"--override-ini=addopts", "`pytest --override-ini=addopts={}`"},
		{"quoted argument", "`pytest '{}'`"},
		// partRunSpan: where the invocation stands in the value
		{"after a dollar sign", "$ pytest {}"},
		{"prose", "pytest {}"},
		{"prose before a span", "pytest {}, working directory `backend/`"},
	} {
		t.Run(c.name, func(t *testing.T) {
			for cluster, want := range map[string]string{"-qkfoo": "selects tests by name (-k)", "-qs": ""} {
				run := strings.Replace(c.run, "{}", cluster, 1)
				if ok, reason := PartRunFilter(run, conv); ok != (want == "") || reason != want {
					t.Errorf("%s\n got %v %q\nwant %q", run, ok, reason, want)
				}
			}
		})
	}
}

// TestPartRoNameCluster holds the ruled refusal of a short-flag cluster carrying `-k` to its reason: it is refused as
// an argument of a pytest command, and nowhere else. The shell accepts the cases marked `ruled`; every other
// answer is the shell's.
func TestPartRoNameCluster(t *testing.T) {
	const (
		tests = "Canonical `pytest rebalancer/tests`."
		xcode = "Canonical: `xcodebuild test -scheme App`"
		wrap  = "Canonical: `./tools/run-all --fast -- <pytest args>`"
		ruled = "selects tests by name (-k)"
	)
	for _, c := range []struct{ name, conv, run, reason string }{
		{"pytest", tests, "`pytest -qkfoo`", ruled},
		{"pytest without k", tests, "`pytest -qs`", ""},
		{"pytest value flag", tests, "`pytest -rk`", ""},
		{"module", tests, "`python3 -m pytest -qkfoo`", ruled},
		{"launcher", tests, "`uv run pytest -qkfoo`", ruled},
		{"prefix program", tests, "`timeout 600 pytest -qkfoo`", ruled},
		{"quoted command", tests, "`bash -lc \"cd backend && pytest -qkfoo rebalancer/tests\"`", ruled},
		{"addopts", tests, "`PYTEST_ADDOPTS=-qkfoo pytest`", ruled},
		{"ini addopts", tests, "`pytest -o addopts=-qkfoo`", ruled},
		{"declared wrapper", wrap, "`./tools/run-all --fast -- -qkfoo`", ruled},
		{"declared wrapper without k", wrap, "`./tools/run-all --fast -- -qs`", ""},
		{"after pytest's own --", tests, "`pytest -- -qkfoo`", ""},
		{"before pytest's own --", tests, "`pytest -qkfoo -- rebalancer/tests`", ruled},

		{"xcodebuild long option", xcode, "`xcodebuild test -scheme App -skipPackagePluginValidation`", ""},
		{"xcodebuild beside pytest", xcode, "`xcodebuild test -skipPackagePluginValidation && pytest -qkfoo`", ruled},
		{"make cluster", "Canonical: `make test`", "`make -sk test`", ""},
		{"make -k alone", "Canonical: `make test`", "`make -k test`", "selects tests by name (-k)"}, // the shell's own refusal
		{"unknown runner after --", "Canonical: `make test`", "`make test -- -qkfoo`", ""},
		{"go test skip", "Canonical: `go test ./...`", "`go test -skip=TestA ./...`", ""},

		{"undeclared", tests, "`pytest -sk rebalancer`", ruled},
		{"declared by curl", tests + " Health: `curl -sk https://localhost/`.", "`pytest -sk rebalancer`", ruled},
		{"declared by curl beside pytest", tests + " `curl -sk https://localhost/ && pytest rebalancer/tests`", "`pytest -sk rebalancer`", ruled},
		{"declared on pytest", tests + " Or `pytest -sk rebalancer`.", "`pytest -sk rebalancer`", ""},
		{"declared through a wrapper", wrap + " as `./tools/run-all --fast -- -qkfoo`", "`./tools/run-all --fast -- -qkfoo`", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			ok, reason := PartRunFilter(c.run, PartRoConventions{Readable: true, Text: []byte(c.conv + "\n")})
			if ok != (c.reason == "") || reason != c.reason {
				t.Errorf("%s with %s\n got %v %q\nwant %q", c.run, c.conv, ok, reason, c.reason)
			}
		})
	}
}
