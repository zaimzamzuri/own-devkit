<?php
// Lists what a StaticPHP build was made from (its downloads/.cache.json),
// one line each, and copies the sources of the named libraries to a folder.
//   php sources.php downloads OUT "gettext gmp ..."
[, $downloads, $out, $names] = $argv;
$from = json_decode((string) file_get_contents("$downloads/.cache.json"), true) ?: exit("no list of downloads\n");
ksort($from);
$copy = explode(' ', $names);
foreach ($from as $name => $a) {
    $s = $a['source'] ?? null;
    if (!$s) {
        continue;
    }
    $git = $s['cache_type'] === 'git';
    $where = $s['resolved_url'] ?? $s['config']['url'] ?? (isset($s['config']['repo']) ? 'https://github.com/' . $s['config']['repo'] : '');
    printf("  %-14s %-12s %s\n", $name, $s['version'] ?? '', trim($where . ($git ? ' at ' : ', SHA-1 ') . $s['hash'], ', '));
    if (!in_array($name, $copy, true)) {
        continue;
    }
    $copy = array_diff($copy, [$name]);
    if ($git) {
        $to = realpath($out) . "/$name-" . substr($s['hash'], 0, 12) . '.tar.gz';
        exec('git -C ' . escapeshellarg("$downloads/{$s['dirname']}") . " archive --format=tar.gz --prefix=$name/ -o " . escapeshellarg($to) . ' HEAD', result_code: $bad);
        $bad === 0 || exit(1);
    } else {
        copy("$downloads/{$s['filename']}", "$out/" . basename($s['filename'])) || exit(1);
    }
}
if ($copy) {
    fwrite(STDERR, 'no source found of ' . implode(', ', $copy) . "\n");
    exit(1);
}
