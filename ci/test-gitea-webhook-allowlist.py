#!/usr/bin/env python3
"""Check that Gitea accepts one optional IPv4 webhook destination only."""

import json
import os
import subprocess
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
PLAYBOOK = ROOT / "ci/playbooks/gitea-webhook-allowlist-contracts.yml"
KEY = "GITEA__webhook__ALLOWED_HOST_LIST"


def render(value):
    with tempfile.TemporaryDirectory(prefix="gitea-webhook-allowlist-") as temp_dir:
        vars_path = Path(temp_dir) / "vars.json"
        output_dir = Path(temp_dir) / "rendered"
        output_dir.mkdir()
        vars_path.write_text(
            json.dumps({"gitea_webhook_allowed_ip": value, "validation_output": str(output_dir)}),
            encoding="utf-8",
        )
        result = subprocess.run(
            ["ansible-playbook", "-i", "localhost,", str(PLAYBOOK), "-e", f"@{vars_path}"],
            cwd=ROOT,
            env={**os.environ, "ANSIBLE_NOCOLOR": "1"},
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            check=False,
        )
        return (
            result.returncode,
            result.stdout,
            (output_dir / "compose.yaml").read_text(encoding="utf-8") if result.returncode == 0 else "",
        )


rc, output, rendered = render("")
assert rc == 0, output
assert f'{KEY}: ""' in rendered

rc, output, rendered = render("192.0.2.65")
assert rc == 0, output
assert f'{KEY}: "192.0.2.65"' in rendered
assert rendered.count(KEY) == 1

for invalid in ("192.0.2.65,192.0.2.66", "192.0.2.65/32", "192.0.2.999", "gitea.internal"):
    rc, output, _ = render(invalid)
    assert rc != 0, f"unexpectedly accepted {invalid!r}"
    assert "must be one IPv4 address without a CIDR or list" in output, output

print("Gitea webhook allowlist contracts passed")
