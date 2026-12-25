"""python3 -I testdata/make.py"""

import json
import os
import shutil
import subprocess
import sys
import tempfile
import time
from collections import Counter
from pathlib import Path

HERE = Path(__file__).resolve().parent
HOOK = HERE.parent / "hooks/korean_gate.py"
PREFIX = "GOOD_KOREAN_GPT_"
RULES = "\u3000규칙 <하나> & 둘\r\n끝\x1f"
ALLOW = '{"verdict":"allow","findings":[]}'
DENY = '{"verdict":"deny","findings":[{"quote":" 한글 ","rule":" 규칙 ","fix":" <수정> & 확인 "}]}'
D = "\u2014"
H = "\u2015"


def stand_in():
    args = sys.argv[1:]
    root = Path(os.environ["PLUGIN_ROOT"])
    work = str(Path.cwd())
    schema = Path(args[args.index("--output-schema") + 1])
    call = {
        "args": [s.replace(work, "$WORK") for s in args],
        "schema": json.loads(schema.read_text(encoding="utf-8")),
        "env": {k: v.replace(str(root), "$ROOT") for k, v in os.environ.items() if k.startswith(PREFIX) or k == "PLUGIN_DATA"},
        "stdin": sys.stdin.buffer.read().decode(),
    }
    (root / "call").write_text(json.dumps(call), encoding="utf-8")
    case = json.loads((root / "case").read_text(encoding="utf-8"))
    if case.get("timeout"):
        time.sleep(10)
    if case["answer"] is not None:
        Path(args[args.index("--output-last-message") + 1]).write_text(case["answer"], encoding="utf-8")
    sys.stderr.buffer.write(case["stderr"].encode())
    sys.exit(case["code"])


def case(name, mode, payload, *, answer=ALLOW, stderr="", code=0, timeout=False, env=None, rules=RULES, files=None):
    return {
        "name": name,
        "mode": mode,
        "input": json.dumps(payload, ensure_ascii=False) if not isinstance(payload, bytes) else "",
        "hex": payload.hex() if isinstance(payload, bytes) else "",
        "env": env or {},
        "rules": rules,
        "files": files or {},
        "answer": answer,
        "stderr": stderr,
        "code": code,
        "timeout": timeout,
    }


def tool(name, value, tool_name="Bash", cwd="", **kw):
    return case(name, "tool", {"tool_name": tool_name, "tool_input": value, "cwd": cwd}, **kw)


def reply(name, text, **kw):
    return case(name, "reply", {"last_assistant_message": text}, **kw)


def cases():
    for mode in ("session", "tool", "reply"):
        for i, payload in enumerate([None, False, 1, [], "한글", b"", b"{", b"{}{}", b"\xff", {}]):
            yield case(f"{mode}-input-{i}", mode, payload)
        yield case(f"{mode}-guard", mode, {"tool_input": "글", "last_assistant_message": "글"}, env={PREFIX + "ACTIVE": "0"})
    yield case("session-unusual", "session", {"k": [None, True]}, rules="\r\n <&>\r글\u00a0")
    yield case("session-empty", "session", {}, rules=" \x1f")
    yield case("session-absent", "session", {}, rules=None)
    yield case("session-replace", "session", b'{"k":"\xfe"}')
    yield case("tool-replace", "tool", b'{"tool_input":"\xe2\x81\xff\\uac00\xf0\x90\x80"}')
    yield case("tool-duplicate", "tool", '{"tool_input":{"z":"삭제","a":"둘","z":"하나"}}'.encode())
    for i, value in enumerate(
        [
            "echo hello",
            "한글",
            "한글" + D,
            "a\nb\nc\nd\n한글\n\n2\n3\n4",
            "가\n2\n3\n4\n나",
            "a\r\nb\rc\n한글\v\f\x1c가\x1d\x1e\x85나\u2028\u2029끝",
            "\u3000\x1f\n글",
            "ㄱ",
            "ㆎ",
            "ᄀ",
            "ᇿ",
            "힣",
            "힤",
            {},
            ["한글"],
            {"command": "", "input": "한글"},
            {"command": False, "input": "한글"},
            {"patch": ["한글", 1]},
            {"command": ["한글", None, True, False, 1.0, 1e-7, 1e16, 100000000000000000001, ["a'b", "\x85"], {"x": "\n"}]},
        ]
    ):
        yield tool(f"shell-{i}", value)
    for i, name in enumerate([None, True, False, 0, 123, {}, [], ["한글", None], {"y": 1, "b": 2}, "mcp__write"]):
        yield tool(f"nested-{i}", {"z": ["한글", 7, {"a": "두 번째"}], "a": {"": "끝"}}, name)
    yield tool("empty-key", {"": {"": "글"}}, "mcp")
    yield tool("array", ["글", ["글" + H]], "mcp")
    yield tool("value", "한글", "mcp")
    yield tool("path-lookup", "한글", env={PREFIX + "CODEX": ""})
    yield tool("name-lookup", "한글", env={PREFIX + "CODEX": "codex"})
    yield tool("missing", "한글", env={PREFIX + "CODEX": "$ROOT/missing"})
    yield tool("empty-rules", "한글", rules="")
    yield tool("custom", "한글", answer=DENY, env={PREFIX + "MODEL": "model a", PREFIX + "EFFORT": "low"})
    for i, path in enumerate(
        [
            "file",
            "file with spaces",
            ".git/config",
            "x/.Git/y",
            r"x\.GIT\y",
            ".gitignore",
            "~/.codex/x",
            "~/.claude/x",
            "~/.agents/x",
            "~/.agents",
            "~/.agents2/x",
            "~/.codex/../file",
            "~/.claude/a/../z",
            "PACKAGE-lock.json",
            "x/Cargo.lock",
            "yarn.lock",
            "x/pnpm-lock.yaml",
            "poetry.lock",
            "uv.lock",
            "uv.lock.txt",
            "yarn.lock/",
            "a/.git/b/../c",
        ]
    ):
        yield tool(f"path-{i}", f"*** Add File: {path}\n+한글{D}", "apply_patch")
    yield tool("cwd", "*** Add File: a/../.agents/file\n+한글", "Edit", "$ROOT")
    for i, patch in enumerate(
        [
            "*** Update File: file\n-한글\n 한글\n+English",
            "*** Delete File: file\n+한글",
            "+한글\n*** End Patch",
            "*** Add File: x\n+far\n-gone\n ctx\n+near\n+한글\n@@\n+second\n+third\n+fourth",
            "*** Update File: a\n*** Move to: b\n+한글\n*** End of File\n+end\n*** Delete File: c\n+안녕",
            "*** Add File: a\n+한글\n*** Update File: b\n+다음\n*** Add File: uv.lock\n+제외\n*** End Patch\n+제외",
            "*** Add File: \n+제외\n*** Add File:   \n+한글",
            "*** Update File: x\r\n+한글\r+한글\u2028+끝",
        ]
    ):
        yield tool(f"patch-{i}", {"input": patch}, ("Edit", "Write", "apply_patch")[i % 3], answer=DENY)
    for i, text in enumerate(
        [
            "",
            "no Hangul" + D,
            None,
            True,
            123,
            ["한글"],
            {"text": "한글"},
            "한글",
            "한글" + D + H,
            "한글" + H + "\n한글" + H,
            "0123456789🙂한글" + D + "abcdefghijklmno",
            "```go\r\n한글" + D + "\r```",
            "~~~\n한글" + H,
            "   ```\n한글\n    ```\n끝",
            "````\n```\n한글\n`````\n끝",
            "~~~\n```\n한글\n~~~ x\n한글\n~~~\n끝",
            "    ```\n한글" + D,
            "한글`" + D + "`",
            "`한글`" + H,
            "한글`" + D,
            "`a``b`한글" + D,
            "\t\u3000\x1f> 한글" + H,
            "    >한글" + D,
            "한글\u2028" + D,
            "한글\r\n" + D,
            "한글<&>" + H,
            "한글" + "🙂" * 19999 + D,
        ]
    ):
        yield reply(f"reply-text-{i}", text)
    for i, answer in enumerate(
        [
            ALLOW,
            DENY,
            DENY.replace("한글", "없음"),
            f"```json\u3000{DENY}\x1f```",
            f"```\n{DENY}\n```",
            "{",
            "[]",
            "null",
            "{}",
            '{"verdict":"other"}',
            '{"verdict":"deny"}',
            '{"verdict":"deny","findings":{}}',
            DENY.replace("deny", "allow"),
            json.dumps(
                {
                    "verdict": "deny",
                    "findings": [None, 1, {}, {"quote": "한글", "rule": True, "fix": [1, None]}, {"quote": "한글"}],
                }
            ),
            None,
        ]
    ):
        yield reply(f"answer-{i}", "한글", answer=answer)
    yield reply("nonzero-valid", "한글", answer=DENY, code=7)
    yield reply("stderr", "한글", answer=None, code=9, stderr="ERROR old\r\n  ERROR 마지막  \x85other")
    yield tool("stderr-tail", "한글", answer="?", stderr="not included" + "글" * 300)
    yield tool("stderr-head", "한글", answer="?", stderr="ERROR" + "글" * 300 + "not included")
    yield tool("failed-local", "한글" + D, answer=None, code=2)
    yield reply("failed-missing", "한글" + H, env={PREFIX + "CODEX": "$ROOT/missing"})
    yield reply("merge", "한글" + D, answer=DENY)
    yield reply("dedup", "한글" + D, answer=DENY.replace("한글", "한글" + D))
    yield reply("timeout", "한글", timeout=True)
    for i, (active, initial) in enumerate(
        [(True, "0"), (True, "2"), ("0", "3"), ([], "3"), ({}, "4"), ([0], " 3\n"), (True, "bad"), (True, "-2")]
    ):
        payload = {"session_id": "a/글.-9_", "stop_hook_active": active, "last_assistant_message": "한글"}
        yield case(f"count-{i}", "reply", payload, files={"a___-9_.count": initial}, answer=DENY)
    for i, session in enumerate([None, False, {}, 0, True, ["글", None], {"z": 2, "x": 1}, "abc🙂"]):
        yield case(f"session-id-{i}", "reply", {"session_id": session, "last_assistant_message": "en"})


def run(c, root):
    def expand(s):
        return s.replace("$ROOT", str(root))

    (root / "hooks").mkdir()
    script = root / "hooks/korean_gate.py"
    shutil.copyfile(HOOK, script)
    if c["rules"] is not None:
        (root / "rules").mkdir()
        (root / "rules/korean.md").write_bytes(c["rules"].encode())
    counts = root / "data/reply-count"
    counts.mkdir(parents=True)
    for name, value in c["files"].items():
        (counts / name).write_text(value, encoding="utf-8")
    fake = root / "codex"
    fake.write_text(f"#!{sys.executable} -I\n" + Path(__file__).read_text(encoding="utf-8"), encoding="utf-8")
    fake.chmod(0o700)
    (root / "case").write_text(json.dumps(c), encoding="utf-8")
    env = {
        "HOME": str(root),
        "PATH": str(root),
        "PLUGIN_ROOT": str(root),
        "PLUGIN_DATA": str(root / "data"),
        PREFIX + "CODEX": str(fake),
        "TMPDIR": str(root),
        **{k: expand(v) for k, v in c["env"].items()},
    }
    cmd = [sys.executable, "-I", str(script), c["mode"]]
    if c["timeout"]:
        program = (
            "import runpy; m=runpy.run_path('hooks/korean_gate.py'); f=m['main']; f.__globals__['JUDGE_TIMEOUT']=1; f(['reply'])"
        )
        cmd = [sys.executable, "-I", "-c", program]
    raw = bytes.fromhex(c["hex"]) if c["hex"] else expand(c["input"]).encode()
    result = subprocess.run(cmd, input=raw, cwd=root, env=env, capture_output=True, timeout=15, check=True)
    assert not result.stderr, result.stderr
    c["output"] = json.loads(result.stdout.decode().replace(str(root), "$ROOT")) if result.stdout else None
    c["counts"] = {p.name: p.read_text(encoding="utf-8") for p in counts.iterdir()}
    if (root / "call").exists():
        c["call"] = json.loads((root / "call").read_text(encoding="utf-8"))
    assert not list(root.glob("good-korean-gpt-*"))


def generate():
    rows = list(cases())
    prompts = []
    schema = None
    for c in rows:
        with tempfile.TemporaryDirectory() as tmp:
            run(c, Path(tmp).resolve())
        if call := c.get("call"):
            current = call.pop("schema")
            assert schema is None or current == schema
            schema = current
            prefix, sep, text = call["stdin"].partition("=== Text to judge ===\n")
            if prefix + sep not in prompts:
                prompts.append(prefix + sep)
            call["prompt"] = prompts.index(prefix + sep)
            call["stdin"] = text
    data = (
        json.dumps({"schema": schema, "prompts": prompts, "cases": rows}, ensure_ascii=False, indent=2)
        .replace(D, r"\u2014")
        .replace(H, r"\u2015")
    )
    (HERE / "golden.json").write_text(data + "\n", encoding="utf-8")
    print(len(rows), Counter(c["mode"] for c in rows), sum("call" in c for c in rows))


if __name__ == "__main__":
    if sys.argv[1:] and sys.argv[1] == "exec":
        stand_in()
    else:
        generate()
