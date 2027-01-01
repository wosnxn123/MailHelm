"""Send a single message with Python 3 and the standard library."""
import json
import os
from urllib.error import HTTPError
from urllib.request import Request, urlopen

env = os.environ
payload = {
    "from": env["MAILHELM_FROM"],
    "to": [env["MAILHELM_TO"]],
    "subject": "Hello",
    "text": "MailHelm",
}
request = Request(
    env["MAILHELM_URL"].rstrip("/") + "/api/v1/send",
    data=json.dumps(payload).encode(),
    headers={
        "Authorization": "Bearer " + env["MAILHELM_API_KEY"],
        "Idempotency-Key": env["MAILHELM_IDEMPOTENCY_KEY"],
        "Content-Type": "application/json",
    },
)
try:
    with urlopen(request, timeout=30) as response:
        print(response.read().decode())
except HTTPError as error:
    raise SystemExit(f"HTTP {error.code}: {error.read().decode()}") from error
