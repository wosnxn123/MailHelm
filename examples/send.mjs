// Node.js 20+ has fetch built in.
function required(name) {
  const value = process.env[name]
  if (!value) throw new Error(`Missing ${name}`)
  return value
}

const root = required('MAILHELM_URL').replace(/\/$/, '')
const response = await fetch(`${root}/api/v1/send`, {
  method: 'POST',
  redirect: 'error',
  signal: AbortSignal.timeout(30000),
  headers: {
    Authorization: `Bearer ${required('MAILHELM_API_KEY')}`,
    'Idempotency-Key': required('MAILHELM_IDEMPOTENCY_KEY'),
    'Content-Type': 'application/json',
  },
  body: JSON.stringify({
    from: required('MAILHELM_FROM'),
    to: [required('MAILHELM_TO')],
    subject: 'Hello',
    text: 'MailHelm',
  }),
})
const result = await response.text()
if (response.status !== 202) throw new Error(`HTTP ${response.status}: ${result}`)
console.log(result)
