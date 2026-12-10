#!/usr/bin/env python3
"""Сид коллекции для trash-flow Maestro: идемпотентно создаёт коллекцию
«Maestro Trash» (удаляет старую с тем же именем, если осталась от упавшего
прогона) и печатает её id для `-e SEED_COLLECTION_ID`.

Использование:
    SEED_COLLECTION_ID=$(python3 scripts/seed-e2e-collection.py) \
        scripts/maestro-e2e.sh .maestro/trash.yaml

Требует поднятый backend стенда (debug OTP, allow_unknown_email).
"""
import json
import sys
import urllib.request

BASE = "http://127.0.0.1:8080/api"
EMAIL = "maestro@example.com"
NAME = "Maestro Trash"


def req(method, path, body=None, token=None):
    data = json.dumps(body).encode() if body is not None else None
    r = urllib.request.Request(
        BASE + path,
        data=data,
        method=method,
        headers={"Content-Type": "application/json"},
    )
    if token:
        r.add_header("Authorization", "Bearer " + token)
    try:
        with urllib.request.urlopen(r, timeout=10) as resp:
            return json.load(resp)
    except urllib.error.HTTPError as e:
        detail = e.read().decode()[:200]
        raise SystemExit(f"{method} {path} -> {e.code}: {detail}")


def main() -> None:
    code = req("POST", "/auth/request-code", {"email": EMAIL})["data"]["code"]
    tok = req("POST", "/auth/verify-code", {"email": EMAIL, "code": code})[
        "data"
    ]["token"]

    existing = req("GET", "/collections", token=tok)["data"]
    items = existing if isinstance(existing, list) else existing.get("items", [])
    for col in items:
        if col.get("name") == NAME and col.get("deleted_at") is None:
            req("DELETE", f"/collections/{col['id']}", token=tok)

    col = req("POST", "/collections", {"name": NAME, "type": "video"}, token=tok)[
        "data"
    ]
    print(col["id"])


if __name__ == "__main__":
    sys.exit(main())
