<?php
declare(strict_types=1);

// managed-by-xuufaa-serv00
$configFile = __DIR__ . '/guestbook-proxy-config.php';
if (!is_file($configFile)) {
    http_response_code(503);
    header('Content-Type: text/plain; charset=utf-8');
    echo 'Guestbook proxy is not configured.';
    exit;
}

$config = require $configFile;
if (!is_array($config)) {
    http_response_code(503);
    header('Content-Type: text/plain; charset=utf-8');
    echo 'Guestbook proxy configuration is invalid.';
    exit;
}
$port = filter_var($config['port'] ?? null, FILTER_VALIDATE_INT, [
    'options' => ['min_range' => 1, 'max_range' => 65535],
]);
$prefix = $config['base_path'] ?? '';
if ($port === false || !is_string($prefix) || !preg_match('~^/(?:[A-Za-z0-9._~-]+/)*[A-Za-z0-9._~-]+$~', $prefix)) {
    http_response_code(503);
    header('Content-Type: text/plain; charset=utf-8');
    echo 'Guestbook proxy configuration is invalid.';
    exit;
}
if (!extension_loaded('curl')) {
    http_response_code(503);
    header('Content-Type: text/plain; charset=utf-8');
    echo 'The PHP cURL extension is required for the guestbook proxy.';
    exit;
}

$requestUri = $_SERVER['REQUEST_URI'] ?? '/';
$requestPath = parse_url($requestUri, PHP_URL_PATH);
if (!is_string($requestPath) || ($requestPath !== $prefix && strncmp($requestPath, $prefix . '/', strlen($prefix) + 1) !== 0)) {
    http_response_code(404);
    exit;
}

$forwardPath = substr($requestPath, strlen($prefix));
if ($forwardPath === '') {
    $forwardPath = '/';
}
$decodedPath = rawurldecode($forwardPath);
foreach (explode('/', $decodedPath) as $segment) {
    if ($segment === '.' || $segment === '..') {
        http_response_code(400);
        exit;
    }
}
$query = $_SERVER['QUERY_STRING'] ?? '';
$target = 'http://127.0.0.1:' . $port . $forwardPath;
if ($query !== '') {
    $target .= '?' . $query;
}

$method = strtoupper($_SERVER['REQUEST_METHOD'] ?? 'GET');
$headers = [
    'Host: 127.0.0.1:' . $port,
    'X-Forwarded-Prefix: ' . $prefix,
    'X-Forwarded-Proto: ' . (
        (!empty($_SERVER['HTTPS']) && strtolower((string) $_SERVER['HTTPS']) !== 'off')
        || (($_SERVER['HTTP_X_FORWARDED_PROTO'] ?? '') === 'https') ? 'https' : 'http'
    ),
];
$remoteAddress = $_SERVER['REMOTE_ADDR'] ?? '';
if ($remoteAddress !== '' && filter_var($remoteAddress, FILTER_VALIDATE_IP)) {
    $headers[] = 'X-Forwarded-For: ' . $remoteAddress;
}

$incomingHeaders = [
    'Accept' => $_SERVER['HTTP_ACCEPT'] ?? '',
    'Content-Type' => $_SERVER['CONTENT_TYPE'] ?? '',
    'Cookie' => $_SERVER['HTTP_COOKIE'] ?? '',
    'Origin' => $_SERVER['HTTP_ORIGIN'] ?? '',
    'Referer' => $_SERVER['HTTP_REFERER'] ?? '',
    'X-Admin-Key' => $_SERVER['HTTP_X_ADMIN_KEY'] ?? '',
];
foreach ($incomingHeaders as $name => $value) {
    if ($value !== '' && strpos($value, "\r") === false && strpos($value, "\n") === false) {
        $headers[] = $name . ': ' . $value;
    }
}

$responseHeaders = [];
$handle = curl_init($target);
curl_setopt_array($handle, [
    CURLOPT_CUSTOMREQUEST => $method,
    CURLOPT_RETURNTRANSFER => true,
    CURLOPT_FOLLOWLOCATION => false,
    CURLOPT_CONNECTTIMEOUT => 3,
    CURLOPT_TIMEOUT => 35,
    CURLOPT_HTTPHEADER => $headers,
    CURLOPT_HEADERFUNCTION => static function ($curl, string $line) use (&$responseHeaders): int {
        $trimmed = trim($line);
        if (preg_match('~^HTTP/\S+\s+\d{3}\b~i', $trimmed)) {
            $responseHeaders = [];
            return strlen($line);
        }
        $separator = strpos($trimmed, ':');
        if ($separator === false) {
            return strlen($line);
        }
        $name = trim(substr($trimmed, 0, $separator));
        $value = trim(substr($trimmed, $separator + 1));
        $hopByHop = [
            'connection', 'content-length', 'keep-alive', 'proxy-authenticate',
            'proxy-authorization', 'te', 'trailer', 'transfer-encoding', 'upgrade',
        ];
        if ($name !== '' && !in_array(strtolower($name), $hopByHop, true)) {
            $responseHeaders[] = $name . ': ' . $value;
        }
        return strlen($line);
    },
]);

if ($method === 'HEAD') {
    curl_setopt($handle, CURLOPT_NOBODY, true);
} elseif (in_array($method, ['POST', 'PUT', 'PATCH', 'DELETE'], true)) {
    $body = file_get_contents('php://input');
    curl_setopt($handle, CURLOPT_POSTFIELDS, $body === false ? '' : $body);
}

$body = curl_exec($handle);
if ($body === false) {
    error_log('Guestbook proxy request failed: ' . curl_error($handle));
    curl_close($handle);
    http_response_code(502);
    header('Content-Type: text/plain; charset=utf-8');
    echo 'Guestbook backend is unavailable.';
    exit;
}

$status = (int) curl_getinfo($handle, CURLINFO_RESPONSE_CODE);
curl_close($handle);
http_response_code($status > 0 ? $status : 502);
foreach ($responseHeaders as $headerLine) {
    $separator = strpos($headerLine, ':');
    $name = $separator === false ? '' : strtolower(substr($headerLine, 0, $separator));
    header($headerLine, $name !== 'set-cookie');
}
if ($method !== 'HEAD') {
    echo $body;
}
