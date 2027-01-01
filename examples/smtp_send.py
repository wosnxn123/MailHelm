"""Submit over STARTTLS and authenticate with a dedicated application password."""
import os
import smtplib
import ssl
from email.message import EmailMessage

env = os.environ
message = EmailMessage()
message["From"] = env["MAILHELM_FROM"]
message["To"] = env["MAILHELM_TO"]
message["Subject"] = "Hello"
message.set_content("MailHelm")
tls = ssl.create_default_context(cafile=env.get("MAILHELM_CLIENT_CA"))
with smtplib.SMTP(env["MAILHELM_SMTP_HOST"], int(env.get("MAILHELM_SMTP_PORT", "2525")), timeout=30) as smtp:
    smtp.starttls(context=tls)
    smtp.login(env["MAILHELM_APP_ID"], env["MAILHELM_SMTP_PASSWORD"])
    refused = smtp.send_message(message)
    if refused:
        raise SystemExit(f"Refused {len(refused)} recipient(s)")
    print("Queued")
