#!/usr/bin/env python3
"""Exercise the visibility migration, including API pagination and retries."""

import json
import subprocess
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlsplit

API = "/api/v1/admin/users"


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_args):
        pass

    def reply(self, body, count=None):
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        if count is not None:
            self.send_header("X-Total-Count", str(count))
        self.end_headers()
        self.wfile.write(json.dumps(body).encode())

    def do_GET(self):
        target = urlsplit(self.path)
        params = parse_qs(target.query)
        assert target.path == API and params["visibility"] == ["public"]
        users = [user for user in self.server.users if user["visibility"] == "public"]
        # Simulate a server-side page size smaller than the requested limit.
        page = int(params["page"][0])
        self.reply(users[page - 1:page], len(users))

    def do_PATCH(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        assert body == {"visibility": "limited"}
        user = next(user for user in self.server.users if self.path == f"{API}/{user['login']}")
        assert user["visibility"] == "public"
        user.update(body)
        self.server.updated.append(user["login"])
        self.reply(user)


def reconcile(server):
    variables = {
        "gitea_config_url": f"http://127.0.0.1:{server.server_port}",
        "gitea_api_validate_certs": True,
        "gitea_runtime": {"admin_user": "admin", "admin_password": "dummy-password"},
    }
    result = subprocess.run(
        ["ansible-playbook", "-i", "localhost,", "ci/playbooks/gitea-user-visibility.yml",
         "-e", json.dumps(variables)],
        text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, check=False,
    )
    assert result.returncode == 0, result.stdout


with ThreadingHTTPServer(("127.0.0.1", 0), Handler) as mock:
    mock.users = [
        {"id": 1, "login": "first", "visibility": "public"},
        {"id": 2, "login": "private", "visibility": "private"},
        {"id": 3, "login": "second", "visibility": "public"},
        {"id": 4, "login": "limited", "visibility": "limited"},
    ]
    mock.updated = []
    threading.Thread(target=mock.serve_forever, daemon=True).start()
    reconcile(mock)
    reconcile(mock)
    assert mock.updated == ["first", "second"]
    assert mock.users[1]["visibility"] == "private"
    assert mock.users[3]["visibility"] == "limited"
    mock.shutdown()
print("Gitea user visibility contracts passed")
