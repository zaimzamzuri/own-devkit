<?php
// Used by try.sh, three ways: on the command line it tries PHP's parts;
// with "ask PORT FILE" it asks PHP-FPM for that page, as a web server does;
// and it's the page.
if (PHP_SAPI !== 'cli') {
    echo 'hello from ', PHP_SAPI, ' ', PHP_VERSION, ' xdebug ', phpversion('xdebug') ?: 'none', "\n";
    exit;
}

if (($argv[1] ?? '') === 'ask') {
    $s = stream_socket_client("tcp://127.0.0.1:$argv[2]") ?: exit(1);
    $say = fn(int $type, string $data) => pack('CCnnCx', 1, $type, 1, strlen($data), 0) . $data;
    $len = fn(string $x) => strlen($x) < 128 ? chr(strlen($x)) : pack('N', strlen($x) | 0x80000000);
    $params = '';
    foreach (['GATEWAY_INTERFACE' => 'CGI/1.1', 'REQUEST_METHOD' => 'GET', 'SCRIPT_FILENAME' => $argv[3], 'SCRIPT_NAME' => '/try.php',
        'REQUEST_URI' => '/try.php', 'QUERY_STRING' => '', 'SERVER_PROTOCOL' => 'HTTP/1.1'] as $k => $v) {
        $params .= $len($k) . $len($v) . $k . $v;
    }
    fwrite($s, $say(1, "\0\1\0\0\0\0\0\0") . $say(4, $params) . $say(4, '') . $say(5, ''));
    $answer = '';
    while (strlen($head = (string) stream_get_contents($s, 8)) === 8) { // each part of the answer: a head of 8 bytes, then what it says
        ['type' => $type, 'size' => $size, 'pad' => $pad] = unpack('Cv/Ctype/nid/nsize/Cpad', $head);
        $data = $size + $pad > 0 ? substr((string) stream_get_contents($s, $size + $pad), 0, $size) : '';
        if ($type === 6 || $type === 7) {
            $answer .= $data;
        }
        if ($type === 3) {
            break;
        }
    }
    echo $answer;
    exit;
}

function must(bool $ok, string $what): void
{
    echo $ok ? '  ok  ' : 'FAIL  ', $what, "\n";
    if (!$ok) {
        exit(1);
    }
}
foreach (['curl', 'dom', 'exif', 'fileinfo', 'gd', 'intl', 'mbstring', 'mysqli', 'openssl', 'pcntl', 'pdo_mysql', 'pdo_pgsql', 'pdo_sqlite', 'readline', 'redis', 'soap', 'sockets', 'sodium', 'xsl', 'zip', 'Zend OPcache'] as $e) {
    must(extension_loaded($e), $e);
}
$money = (new NumberFormatter('de_DE', NumberFormatter::CURRENCY))->formatCurrency(1234.5, 'EUR');
must($money === "1.234,50\u{a0}€", "money in German: $money");
must(collator_compare(new Collator('sv_SE'), 'ö', 'z') > 0, 'sorting in Swedish');
foreach (['webp', 'avif', 'png', 'jpeg', 'gif'] as $kind) {
    ob_start();
    ("image$kind")(imagecreatetruecolor(20, 20));
    must(strlen((string) ob_get_clean()) > 20, "a picture as $kind");
}
must((bool) gd_info()['FreeType Support'], 'text on pictures');
must(strlen(sodium_crypto_secretbox_keygen()) === 32, 'sodium');
must(password_verify('x', password_hash('x', PASSWORD_ARGON2ID)), 'Argon2 passwords');
must(iconv('UTF-8', 'ISO-8859-1', 'é') === "\xe9", 'iconv');
$db = new PDO('sqlite::memory:');
must(version_compare((string) $db->query('SELECT sqlite_version()')->fetchColumn(), '3.35', '>='), 'SQLite');
$z = new ZipArchive();
$file = sys_get_temp_dir() . '/own-try.zip';
must($z->open($file, ZipArchive::CREATE | ZipArchive::OVERWRITE) === true && $z->addFromString('a.txt', 'a') && $z->close() && unlink($file), 'a zip');
must((bool) preg_match('/^\p{L}+$/u', 'größe'), 'regular expressions');
must(str_contains((string) file_get_contents('https://www.php.net/releases/?json&max=1'), 'version'), 'https');
$c = curl_init('https://www.php.net/releases/?json&max=1');
curl_setopt_array($c, [CURLOPT_RETURNTRANSFER => true, CURLOPT_FOLLOWLOCATION => true]);
must(str_contains((string) curl_exec($c), 'version'), 'https with curl: ' . curl_error($c));
