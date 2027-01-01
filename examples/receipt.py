"""Run in your trusted adapter after verifying the provider's original event."""
import hashlib
import hmac
import json
import os
import time
from urllib.request import Request, urlopen

env = os.environ
body = json.dumps({
    "event_id": env["MAILHELM_EVENT_ID"],
    "delivery_id": env["MAILHELM_DELIVERY_ID"],
    "outcome": env["MAILHELM_OUTCOME"],
}).encode()
stamp = str(int(time.time()))
signature = hmac.new(
    env["MAILHELM_RECEIPT_KEY"].encode(),
    stamp.encode() + b"." + body,
    hashlib.sha256,
).hexdigest()
request = Request(
    env["MAILHELM_URL"].rstrip("/") + "/api/v1/receipts",
    data=body,
    headers={
        "Content-Type": "application/json",
        "X-MailHelm-Timestamp": stamp,
        "X-MailHelm-Signature": signature,
    },
)
with urlopen(request, timeout=10) as response:
    print(response.read().decode())
