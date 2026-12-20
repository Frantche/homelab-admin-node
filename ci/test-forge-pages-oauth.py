#!/usr/bin/env python3
import json
import subprocess
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

API = "/api/v1/user/applications/oauth2"
KV = "/v1/homelab/data/gitea/forge-pages"
CALLBACK = "https://pages.example.com/callback"
SECRET = "dummy-once-only"


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_args):
        pass

    def reply(self, status, data):
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("X-Total-Count", str(len(self.server.apps)))
        self.end_headers()
        self.wfile.write(json.dumps(data).encode())

    def do_GET(self):
        if self.path == API + "?limit=50":
            self.reply(200, self.server.apps)
        elif self.path == KV and self.server.saved:
            self.reply(200, {"data": {"data": self.server.saved}})
        else:
            self.reply(404, {})

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        self.server.posts.append(self.path)
        if self.path == API:
            assert body == dict(name="Forge Pages", confidential_client=True,
                                redirect_uris=[CALLBACK], skip_secondary_authorization=False)
            self.server.apps.append(dict(body, client_id="id"))
            self.reply(201, dict(body, client_id="id", client_secret=SECRET))
        elif self.path == KV:
            assert self.headers["X-Vault-Token"] == "test-token"
            assert body["options"] == {"cas": 0}
            self.server.saved = body["data"]
            self.reply(200, {})
        else:
            self.reply(404, {})


def run(server, success):
    url = f"http://127.0.0.1:{server.server_port}"
    settings = {
        "gitea_config_url": url, "openbao_config_url": url,
        "service_domains": {"openbao": "bao.example.com"},
        "gitea_api_validate_certs": True,
        "gitea_runtime": {"admin_user": "admin", "admin_password": "dummy-password"},
        "openbao": {"root_token": "test-token"},
        "openbao_config": {"secret_engines": [{"path": "homelab", "type": "kv-v2"}]},
        "gitea_config": {"forge_pages_oauth": {
            "name": "Forge Pages", "redirect_uri": CALLBACK,
            "openbao": {"mount": "homelab", "path": "gitea/forge-pages"},
        }},
    }
    result = subprocess.run(
        ["ansible-playbook", "-i", "localhost,", "ci/playbooks/forge-pages-oauth.yml",
         "-e", json.dumps(settings)], text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
        check=False,
    )
    assert SECRET not in result.stdout
    assert (result.returncode == 0) == success, result.stdout


with ThreadingHTTPServer(("127.0.0.1", 0), Handler) as mock:
    mock.apps, mock.posts, mock.saved = [], [], None
    threading.Thread(target=mock.serve_forever, daemon=True).start()
    run(mock, True)
    assert mock.saved == {"client_id": "id", "client_secret": SECRET}
    run(mock, True)
    mock.saved["client_id"] = "mismatch"
    run(mock, False)
    mock.saved = None
    run(mock, False)
    assert mock.posts == [API, KV]
    mock.shutdown()
print("Forge Pages OAuth contracts passed")
