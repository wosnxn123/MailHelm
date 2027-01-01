<?php
// PHP 8.1+ with ext-curl.
declare(strict_types=1);

function required(string $name): string {
    $value = getenv($name);
    if ($value === false || $value === '') {
        throw new InvalidArgumentException("Missing $name");
    }
    return $value;
}

$request = curl_init(rtrim(required('MAILHELM_URL'), '/') . '/api/v1/send');
curl_setopt_array($request, [
    CURLOPT_POST => true,
    CURLOPT_RETURNTRANSFER => true,
    CURLOPT_TIMEOUT => 30,
    CURLOPT_HTTPHEADER => [
        'Content-Type: application/json',
        'Authorization: Bearer ' . required('MAILHELM_API_KEY'),
        'Idempotency-Key: ' . required('MAILHELM_IDEMPOTENCY_KEY'),
    ],
    CURLOPT_POSTFIELDS => json_encode([
        'from' => required('MAILHELM_FROM'),
        'to' => [required('MAILHELM_TO')],
        'subject' => 'Hello',
        'text' => 'MailHelm',
    ], JSON_THROW_ON_ERROR),
]);
$response = curl_exec($request);
if ($response === false) {
    throw new RuntimeException(curl_error($request));
}
$status = curl_getinfo($request, CURLINFO_RESPONSE_CODE);
if ($status !== 202) {
    throw new RuntimeException("HTTP $status: $response");
}
echo $response;
