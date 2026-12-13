import hashlib
import json
import platform
import re
import subprocess
import sys
import tempfile
from pathlib import Path

assets = Path(sys.argv[1]).resolve()
asset_name = sys.argv[2]
binary = assets / asset_name
digests = {
    name: digest
    for digest, name in (
        line.split() for line in (assets / "SHA256SUMS").read_text().splitlines()
    )
}
actual = hashlib.sha256(binary.read_bytes()).hexdigest()
assert actual == digests[asset_name], asset_name
print(f"{platform.system()} {platform.machine()} {asset_name} sha256:{actual}")
if platform.system() != "Windows":
    binary.chmod(0o755)


def run(*args, data=None, cwd=None, check=True):
    result = subprocess.run(
        args, input=None if data is None else json.dumps(data),
        cwd=cwd, capture_output=True, text=True, check=False, timeout=60,
    )
    if check and result.returncode:
        raise RuntimeError(f"{args[1]} failed ({result.returncode}): {result.stderr}")
    return result


assert run(str(binary), "--version").stdout.strip() == "repo-knowledge 0.15.1"


def rk(root, command, *args, **kwargs):
    return run(str(binary), command, "--target", str(root), *args, cwd=root, **kwargs)


with tempfile.TemporaryDirectory(prefix="rk-pilot-") as temp:
    measured = {}
    for profile in ("full", "compact"):
        root = Path(temp) / profile
        root.mkdir()
        run("git", "init", cwd=root)
        (root / "src").mkdir()
        source = root / "src/service.py"
        source.write_text("SOURCE_CONTENT_MARKER = True\n", encoding="utf-8")
        (root / "docs").mkdir()
        (root / "docs/index.md").write_text("# Pilot documentation\n", encoding="utf-8")
        run("git", "add", ".", cwd=root)
        run("git", "-c", "user.name=Pilot", "-c", "user.email=pilot@example.invalid",
            "-c", "commit.gpgsign=false", "commit", "-m", "Seed pilot project", cwd=root)
        rk(root, "install", "--agent", "codex", "--agent-preflight", "codex=strict",
           "--preflight-context", profile, "--source", "local", "--ref", "v0.15.1")
        rk(root, "doctor", "--live-hooks")
        metrics = json.loads(rk(root, "hook-context", "--agent", "codex", "--metrics").stdout)
        assert metrics["profile"] == profile, metrics
        measured[profile] = metrics["bytes"]
        startup = {"session_id": "release-pilot-session", "source": "startup"}
        shell = dict(startup, tool_name="Bash", tool_input={"command": "git status"})
        output = rk(root, "hook-context", "--agent", "codex", data=startup).stdout
        assert "SOURCE_CONTENT_MARKER" not in output
        token = re.search(r"--token ([0-9a-f]{64})", output).group(1)
        before = rk(root, "preflight-gate", "--agent", "codex", data=shell).stdout
        assert json.loads(before)["hookSpecificOutput"]["permissionDecision"] == "deny"
        rk(root, "preflight-activate", "--token", token, "--route", "docs/index.md")
        after = rk(root, "preflight-gate", "--agent", "codex", data=shell).stdout
        assert json.loads(after)["hookSpecificOutput"]["permissionDecision"] == "allow"
        rk(root, "evidence-run", "--token", token, "--label", "version-smoke", "--",
           str(binary), "--version")
        with (root / "docs/index.md").open("a", encoding="utf-8") as index:
            index.write("\nAdditional pilot route information.\n")
        invalidated = rk(root, "preflight-gate", "--agent", "codex", data=shell).stdout
        assert json.loads(invalidated)["hookSpecificOutput"]["permissionDecision"] == "deny"
        stale = rk(root, "evidence-run", "--token", token, "--label", "version-smoke", "--",
                   str(binary), "--version", check=False)
        assert stale.returncode != 0
        print(f"{profile}: {metrics['bytes']} bytes, doctor and strict session passed")
    assert 0 < measured["compact"] < measured["full"], measured
